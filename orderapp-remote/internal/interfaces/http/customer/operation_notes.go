package customer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/labstack/echo/v4"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"orderapp/internal/domain/operationnote"
	"orderapp/internal/interfaces/http/support"
	"strconv"
)

func (h customerHandler) operationNotes(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return echo.NewHTTPError(400, "客户无效")
	}
	notes, err := h.customer.OperationNotes(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(200, notes)
}

func readReferenceImage(f *multipart.FileHeader) (operationnote.Image, error) {
	var out operationnote.Image
	if f.Size > maxCustomerAssetUploadBytes {
		return out, fmt.Errorf("单张图片最多 8 MiB")
	}
	file, err := f.Open()
	if err != nil {
		return out, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxCustomerAssetUploadBytes+1))
	if err != nil {
		return out, err
	}
	if len(raw) > maxCustomerAssetUploadBytes {
		return out, fmt.Errorf("单张图片最多 8 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return out, fmt.Errorf("请选择有效的 JPG、PNG 或 WebP 图片")
	}
	if int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return out, fmt.Errorf("图片像素过大，请缩小后重试")
	}
	original, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return out, fmt.Errorf("图片读取失败")
	}
	size := max(cfg.Width, cfg.Height, 256)
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*256/size), max(1, cfg.Height*256/size)))
	draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), original, original.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 85}); err != nil {
		return out, err
	}
	return operationnote.Image{ContentType: "image/" + format, Data: raw, Thumbnail: buf.Bytes()}, nil
}

func (h customerHandler) saveOperationNote(c echo.Context) error {
	customer, err := strconv.ParseInt(c.Param("id"), 10, 64)
	op, opErr := strconv.ParseInt(c.Param("operation"), 10, 64)
	if err != nil || opErr != nil || customer <= 0 || op <= 0 {
		return echo.NewHTTPError(400, "客户或工序无效")
	}
	req := c.Request()
	req.Body = http.MaxBytesReader(c.Response(), req.Body, 64<<20)
	if err = req.ParseMultipartForm(8 << 20); err != nil {
		return c.JSON(400, map[string]string{"error": "无法读取图片，本次上传合计最多 64 MiB"})
	}
	form := req.MultipartForm
	defer form.RemoveAll()
	rev, err := strconv.ParseInt(req.FormValue("revision"), 10, 64)
	if err != nil || rev < 0 {
		return echo.NewHTTPError(400, "版本无效")
	}
	cmd := operationnote.Save{CustomerID: customer, OperationID: op, Actor: support.ActorOf(c), Note: operationnote.Note{Revision: rev, Text: req.FormValue("text")}}
	if fields, grouped := form.Value["entries"]; grouped {
		if len(fields) != 1 || json.Unmarshal([]byte(fields[0]), &cmd.NewEntries) != nil || cmd.NewEntries == nil {
			return echo.NewHTTPError(400, "工序备注清单无效")
		}
	} else if err = json.Unmarshal([]byte(req.FormValue("keep")), &cmd.ImageIDs); err != nil {
		return echo.NewHTTPError(400, "图片清单无效")
	}
	for _, file := range form.File["images"] {
		img, err := readReferenceImage(file)
		if err != nil {
			return c.JSON(400, map[string]string{"error": err.Error()})
		}
		cmd.Images = append(cmd.Images, img)
	}
	result, err := h.customer.SaveOperationNote(req.Context(), cmd)
	if errors.Is(err, operationnote.ErrChanged) {
		return c.JSON(409, map[string]string{"error": err.Error()})
	}
	if err != nil {
		return c.JSON(400, map[string]string{"error": err.Error()})
	}
	return c.JSON(200, result)
}

func (h customerHandler) operationNoteImage(c echo.Context) error {
	customer, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	op, _ := strconv.ParseInt(c.Param("operation"), 10, 64)
	id, _ := strconv.ParseInt(c.Param("image"), 10, 64)
	img, err := h.customer.OperationNoteImage(c.Request().Context(), customer, op, id, c.QueryParam("size") == "thumb")
	if err != nil {
		return echo.NewHTTPError(404, "图片不可用")
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.Blob(200, img.ContentType, img.Data)
}
