package management

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (c *InventoryClient) ZQL(ctx context.Context, statement string) (json.RawMessage, error) {
	reader, ok := any(c.sdk).(interface {
		ZqlRaw(context.Context, string) (json.RawMessage, error)
	})
	if !ok {
		return nil, output.Failure(output.General, "This build lacks the SDK ZQL response support.")
	}
	reply, err := reader.ZqlRaw(ctx, statement)
	if err != nil {
		return nil, apiError(ctx, err)
	}
	var envelope struct {
		Results []map[string]json.RawMessage `json:"results"`
		Error   json.RawMessage              `json:"error"`
	}
	if err := json.Unmarshal(reply, &envelope); err != nil || envelope.Results == nil ||
		len(envelope.Error) > 0 && !bytes.Equal(envelope.Error, []byte("null")) {
		return nil, output.Failure(output.API, "The ZQL response omitted a valid results array.")
	}
	for _, set := range envelope.Results {
		records := set["inventories"]
		if set == nil || len(records) > 0 && records[0] != '[' && !bytes.Equal(records, []byte("null")) {
			return nil, output.Failure(output.API, "The ZQL response contains an invalid result set.")
		}
	}
	return reply, nil
}
