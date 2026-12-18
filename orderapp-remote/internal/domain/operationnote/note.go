// Package operationnote describes the customer instructions shown on a manufacturing task.
package operationnote

import "errors"

var ErrChanged = errors.New("工序备注已被修改，请重新载入后再保存")

type Note struct {
	Revision int64   `json:"revision"`
	Text     string  `json:"text"`
	ImageIDs []int64 `json:"image_ids"`
}
type Option struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Note
}
type CustomerNote struct {
	CustomerID   int64  `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Note
}
type Image struct {
	ContentType string
	Data        []byte
	Thumbnail   []byte
}
type Save struct {
	CustomerID, OperationID int64
	Actor                   string
	Note
	Images []Image
}
