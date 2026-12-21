package production

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	customerapp "orderapp/internal/application/customer"
	productionapp "orderapp/internal/application/production"
	"orderapp/internal/domain/operationnote"
	customerpg "orderapp/internal/infrastructure/postgres/customer"
	productionpg "orderapp/internal/infrastructure/postgres/production"
	customerhttp "orderapp/internal/interfaces/http/customer"
	"strconv"
	"testing"
)

func TestCustomerOperationNotesAcrossArchiveAndWorkstation(t *testing.T) {
	pool, schema := newProductionFlowTestDB(t)
	ctx := context.Background()
	_, _, wo := createSubmittedFullStockTypedPlan(t, ctx, pool, schema, 89176)
	e := newProductionFlowTestEcho(pool, schema)
	registerProductionWorkstationAPI(e, productionapp.NewService(productionpg.NewRepository(pool, schema)))
	customerhttp.RegisterRoutes(e, customerhttp.Dependencies{Customer: customerapp.NewService(customerpg.NewRepository(pool, schema, t.TempDir()))})
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 INSERT INTO %[1]s.customers(id,name) VALUES(901,'测试 NB'),(902,'测试 乙');
 INSERT INTO %[1]s.manufacturing_operations(id,name,status) VALUES(901,'包装','active'),(902,'烘焙','active');
 UPDATE %[1]s.work_orders SET related_orders_snapshot_json='[{"order_id":91,"order_item_id":91,"customer_id":901,"customer_name":"测试 NB"},{"order_id":92,"order_item_id":92,"customer_id":902,"customer_name":"测试 乙"}]' WHERE id=%[2]d;
 UPDATE %[1]s.job_cards SET operation_id=901 WHERE work_order_id=%[2]d;
 INSERT INTO %[1]s.job_cards(id,work_order_id,operation_id,status) VALUES(99991,%[2]d,902,'pending'),(99992,%[2]d,901,'running');`, schema, wo))
	var card int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT min(id) FROM %s.job_cards WHERE work_order_id=$1", schema), wo).Scan(&card); err != nil {
		t.Fatal(err)
	}
	get := func(path string, status int) []byte {
		t.Helper()
		res := serveMultilevelProductionJSON(t, e, "GET", path, nil)
		if res.Code != status {
			t.Fatalf("GET %s: %d %s", path, res.Code, res.Body.String())
		}
		return res.Body.Bytes()
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	base := "/api/customers/901/operation-notes"
	save := func(customer int, rev int64, note string, keep []int64, files [][]byte, status int, entries ...string) operationnote.Note {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		ids, _ := json.Marshal(keep)
		form.WriteField("keep", string(ids))
		form.WriteField("revision", strconv.FormatInt(rev, 10))
		form.WriteField("text", note)
		if len(entries) > 0 {
			form.WriteField("entries", entries[0])
		}
		for i, raw := range files {
			p, err := form.CreateFormFile("images", fmt.Sprintf("label-%d.png", i))
			if err != nil {
				t.Fatal(err)
			}
			p.Write(raw)
		}
		form.Close()
		req := httptest.NewRequest("PUT", fmt.Sprintf("/api/customers/%d/operation-notes/901", customer), &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("save %d: %s", rec.Code, rec.Body.String())
		}
		var out operationnote.Note
		if status == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	a := save(901, 0, "自定义背标、227g黑白咖啡豆袋", nil, [][]byte{pngBytes.Bytes(), pngBytes.Bytes()}, 200)
	if len(a.ImageIDs) != 2 || a.ImageIDs[0] == a.ImageIDs[1] {
		t.Fatal(a)
	}
	// Match an existing version created before the entries column was populated.
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.customer_operation_note_versions SET entries=NULL WHERE id=%d", schema, a.Revision))
	b := save(902, 0, "乙的文字", nil, nil, 200)
	save(901, a.Revision, "不应保存", nil, [][]byte{pngBytes.Bytes(), []byte("broken")}, 400)
	if !bytes.Contains(get(base, 200), []byte(a.Text)) {
		t.Fatal("prior configuration lost")
	}
	notesFor := func(id int64) map[int64]operationnote.Note {
		t.Helper()
		var overview productionapp.ProductionWorkstationOverview
		if err := json.Unmarshal(get("/api/production/workstation-overview", 200), &overview); err != nil {
			t.Fatal(err)
		}
		for _, task := range overview.Tasks {
			if task.JobCardID == id {
				out := map[int64]operationnote.Note{}
				for _, order := range task.RelatedOrders {
					if n := order.CustomerOperationNote; n != nil {
						out[order.CustomerID] = *n
					}
				}
				return out
			}
		}
		t.Fatalf("missing task %d", id)
		return nil
	}
	if n := notesFor(card); n[901].Revision != a.Revision || n[902].Revision != b.Revision {
		t.Fatal(n)
	}
	if len(notesFor(99991)) != 0 || len(notesFor(99992)) != 0 {
		t.Fatal("other operation or legacy running card received note")
	}
	imageURL := func(card, id int64) string {
		return fmt.Sprintf("/api/production/workstation/tasks/%d/note-images/%d", card, id)
	}
	if !bytes.Equal(get(imageURL(card, a.ImageIDs[1]), 200), pngBytes.Bytes()) {
		t.Fatal("original differs")
	}
	get(imageURL(99991, a.ImageIDs[0]), 404)
	get(fmt.Sprintf("%s/901/images/%d?size=thumb", base, a.ImageIDs[0]), 200)
	// Freeze in the same transaction as the status change (also used by batch start).
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.job_cards SET status='running' WHERE id=%d", schema, card))
	groups := fmt.Sprintf(`[{"text":"贴正标","image_ids":[%d]},{"text":"贴背标","new_image_count":1}]`, a.ImageIDs[0])
	c := save(901, a.Revision, "", nil, [][]byte{pngBytes.Bytes()}, 200, groups)
	if len(c.Entries) != 2 || c.Entries[0].Text != "贴正标" || c.Entries[1].Text != "贴背标" ||
		len(c.Entries[0].ImageIDs) != 1 || c.Entries[0].ImageIDs[0] != a.ImageIDs[0] || len(c.Entries[1].ImageIDs) != 1 {
		t.Fatalf("missing ordered note groups: %+v", c.Entries)
	}
	var listed []operationnote.Option
	if err := json.Unmarshal(get(base, 200), &listed); err != nil {
		t.Fatal(err)
	}
	foundGroup := false
	for _, op := range listed {
		if op.ID == 901 && op.Revision == c.Revision && len(op.Entries) == 2 {
			foundGroup = true
		}
	}
	if !foundGroup {
		t.Fatalf("missing grouped note in archive: %+v", listed)
	}
	groupedImage := c.Entries[1].ImageIDs[0]
	save(901, c.Revision, "单条保存不能覆盖两条", nil, nil, 409)
	save(901, c.Revision, "", nil, nil, 400, `[{"text":"上传未齐","new_image_count":1}]`)
	save(901, c.Revision, "", nil, nil, 400, fmt.Sprintf(`[{"image_ids":[%d]},{"image_ids":[%d]}]`, groupedImage, groupedImage))
	save(901, a.Revision, "stale", nil, nil, 409)
	if n := notesFor(card); n[901].Revision != a.Revision {
		t.Fatal(n)
	}
	get(imageURL(card, groupedImage), 404)
	get(imageURL(card, a.ImageIDs[1]), 200)
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("UPDATE %s.job_cards SET status='completed' WHERE id=%d", schema, card))
	get(imageURL(card, a.ImageIDs[1]), 200)
	var detail productionapp.WorkOrderDetail
	if err := json.Unmarshal(get(fmt.Sprintf("/api/produce/work-orders/%d", wo), 200), &detail); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, jc := range detail.JobCards {
		if jc.ID == card {
			for _, note := range jc.CustomerNotes {
				if note.Revision == a.Revision {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("missing completed history")
	}
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf("INSERT INTO %s.job_cards(id,work_order_id,operation_id,status) VALUES(99993,%d,901,'pending')", schema, wo))
	if n := notesFor(99993); n[901].Revision != c.Revision || len(n[901].ImageIDs) != 2 || len(n[901].Entries) != 2 {
		t.Fatal(n)
	}
	get(imageURL(99993, groupedImage), 200)
	mustExecProductionFlowTestSQL(t, ctx, pool, fmt.Sprintf(`
 UPDATE %[1]s.job_cards SET status='running' WHERE id=99993;
 INSERT INTO %[1]s.job_cards(id,work_order_id,operation_id,status) VALUES(99994,%[2]d,901,'pending');`, schema, wo))
	save(901, c.Revision, "", nil, nil, 200, "[]")
	if _, visible := notesFor(99994)[901]; visible {
		t.Fatal("cleared note visible")
	}
	if n := notesFor(99993)[901]; n.Revision != c.Revision || len(n.Entries) != 2 || n.Entries[1].Text != "贴背标" {
		t.Fatalf("grouped note missing on running card after archive edit: %+v", n)
	}
	get(imageURL(card, a.ImageIDs[0]), 200)
	get(imageURL(99993, groupedImage), 200)
	get(imageURL(99994, groupedImage), 404)
	assertProductionFlowCount(t, pool, schema, "audit_logs", "field='customer_operation_note'", 4)
}
