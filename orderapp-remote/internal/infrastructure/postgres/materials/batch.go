package materials

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	catalogapp "orderapp/internal/application/catalog"
	materialsapp "orderapp/internal/application/materials"
	postgresinfra "orderapp/internal/infrastructure/postgres"
	postgrescatalog "orderapp/internal/infrastructure/postgres/catalog"
)

func (r Repository) CreateBatch(ctx context.Context, cmd materialsapp.CreateBatchCommand) ([]materialsapp.Material, error) {
	input, err := json.Marshal(cmd.Input)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(input))
	actorKey := "actor:" + cmd.Actor
	if cmd.EmployeeID > 0 {
		actorKey = "employee:" + strconv.FormatInt(cmd.EmployeeID, 10)
	}
	var rows []materialsapp.Material
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		insert := fmt.Sprintf(`INSERT INTO %s.material_batch_requests(actor_key,request_key,payload_hash,response) VALUES($1,$2,$3,'[]') ON CONFLICT(actor_key,request_key) DO NOTHING`, r.schema)
		result, err := tx.Exec(ctx, insert, actorKey, cmd.RequestKey, hash)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			var previousHash string
			var response []byte
			if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT payload_hash,response FROM %s.material_batch_requests WHERE actor_key=$1 AND request_key=$2", r.schema), actorKey, cmd.RequestKey).Scan(&previousHash, &response); err != nil {
				return err
			}
			if previousHash != hash {
				return materialsapp.ErrBatchKeyConflict
			}
			return json.Unmarshal(response, &rows)
		}
		txctx := postgresinfra.WithTransaction(ctx, tx)
		for i, row := range cmd.Input.Rows {
			created, err := r.createBatchRow(txctx, tx, cmd, row)
			if err != nil {
				return fmt.Errorf("第 %d 行（%s）：%w", i+1, row.Name, err)
			}
			rows = append(rows, created)
		}
		response, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, fmt.Sprintf("UPDATE %s.material_batch_requests SET response=$3 WHERE actor_key=$1 AND request_key=$2", r.schema), actorKey, cmd.RequestKey, response)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r Repository) createBatchRow(ctx context.Context, tx pgx.Tx, cmd materialsapp.CreateBatchCommand, row materialsapp.BatchRow) (materialsapp.Material, error) {
	input := materialsapp.MaterialInput{
		Name: row.Name, Unit: row.Unit, BatchNo: row.BatchNo, MinLevelQty: row.MinLevelQty,
		SupplyMode: row.SupplyMode, IndustryFields: row.IndustryFields,
		IndustryFieldTemplateID: cmd.Input.IndustryFieldTemplateID,
	}
	created, err := r.Create(ctx, materialsapp.CreateCommand{
		Actor: cmd.Actor, Input: input, OwnerType: cmd.Input.OwnerType, OwnerCustomerID: cmd.Input.OwnerCustomerID,
	})
	if err != nil {
		return materialsapp.Material{}, err
	}
	if row.GroupID > 0 {
		_, err := postgrescatalog.NewRepository(r.pool, r.schema).SaveBusinessGroupAssignment(ctx, catalogapp.BusinessGroupAssignment{
			Actor: cmd.Actor, UsageKey: catalogapp.BusinessGroupUsageMaterialCatalog, ObjectKey: "material", ObjectID: created.ID,
			GroupID: row.GroupID, GroupItemID: row.GroupItemID, CustomerCatalogNodeID: row.CustomerCatalogNodeID,
			OwnerCustomerID: &cmd.Input.OwnerCustomerID, UseDefaultMaterialGroup: row.UseDefaultMaterialGroup, SortOrder: 100,
		})
		if err != nil {
			return materialsapp.Material{}, err
		}
	}
	records, err := listMatchingMaterials(ctx, tx, r.schema, "", "all", 1, 0, true, "", 0, created.ID)
	if err != nil {
		return materialsapp.Material{}, err
	}
	if len(records) != 1 {
		return materialsapp.Material{}, fmt.Errorf("无法读取新建物料 %s", created.Code)
	}
	return materialToApp(records[0]), nil
}
