package management

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	sdk "github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/client"
	sdkerrors "github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/errors"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	Hosts      = "v1/hosts"
	Instances  = "v1/vm-instances"
	Zones      = "v1/zones"
	Clusters   = "v1/clusters"
	Volumes    = "v1/volumes"
	VSwitches  = "v1/l2-networks/virtual-switch"
	PortGroups = "v1/l3-networks/port-group"
	NICs       = "v1/vm-instances/nics"
	L3Networks = "v1/l3-networks"
)

type Inventory map[string]any

func (row Inventory) Text(key string) string {
	value, _ := row[key].(string)
	return value
}

type InventoryClient struct {
	sdk *sdk.ZSClient
}

func NewInventoryClient(entry config.Context, readOnly bool) (*InventoryClient, error) {
	if !entry.HasCredentials() || entry.Type() == config.Account && !validSessionID(entry.SessionUUID) {
		return nil, output.Failure(output.Auth, "The selected context has no usable credentials. Log in again.")
	}
	endpoint, err := ParseEndpoint(entry.Endpoint)
	if err != nil {
		return nil, err
	}
	client, err := savedClient(endpoint, entry, readOnly)
	if err != nil {
		return nil, err
	}
	return &InventoryClient{sdk: client}, nil
}

type Page struct {
	Items []Inventory `json:"items" yaml:"items"`
	Total *int        `json:"total,omitempty" yaml:"total,omitempty"`
}

type inventoryResponse struct {
	Inventories []Inventory     `json:"inventories"`
	Inventory   Inventory       `json:"inventory"`
	Total       json.RawMessage `json:"total"`
}

func (c *InventoryClient) Page(ctx context.Context, resource string, params *param.QueryParam) (Page, error) {
	// The SDK's typed views coalesce absent numeric fields to zero. Its normal
	// full-envelope listing preserves their presence and uses the same transport.
	var document *jsonutils.JSONDict
	if err := c.sdk.ListWithRespKey(ctx, resource, "", params, &document); err != nil {
		return Page{}, apiError(ctx, err)
	}
	var response inventoryResponse
	if err := decodeDocument(document, &response); err != nil {
		return Page{}, err
	}
	page := Page{Items: response.Inventories}
	if raw := string(response.Total); raw != "" && raw != "null" {
		total, err := strconv.Atoi(strings.Trim(raw, "\""))
		if err != nil || total < 0 {
			return Page{}, output.Failure(output.API, "The inventory response contains an invalid total.")
		}
		page.Total = &total
	}
	count := params.Get("count") == "true"
	if page.Total == nil && (count || params.Get("replyWithCount") == "true") {
		return Page{}, output.Failure(output.API, "The inventory response omitted its total.")
	}
	if page.Items == nil {
		if !count {
			return Page{}, output.Failure(output.API, "The inventory response omitted its inventory list.")
		}
		page.Items = []Inventory{}
	}
	for _, row := range page.Items {
		if row == nil || (params.Get("groupBy") == "" && !IsUUID(row.Text("uuid"))) {
			return Page{}, output.Failure(output.API, "The inventory response contains a missing or invalid resource UUID.")
		}
	}
	return page, nil
}

func (c *InventoryClient) Get(ctx context.Context, resource, uuid string) (Inventory, error) {
	if !IsUUID(uuid) {
		return nil, output.Failure(output.Usage, "Expected a resource UUID.")
	}
	var document *jsonutils.JSONDict
	if err := c.sdk.GetWithRespKey(ctx, resource, uuid, "", nil, &document); err != nil {
		return nil, apiError(ctx, err)
	}
	var response inventoryResponse
	if err := decodeDocument(document, &response); err != nil {
		return nil, err
	}
	row := response.Inventory
	if row == nil {
		switch {
		case response.Inventories == nil:
			return nil, output.Failure(output.API, "The detail response omitted its inventory.")
		case len(response.Inventories) == 0:
			return nil, output.Failure(output.NotFound, "The requested resource was not found.")
		case len(response.Inventories) != 1:
			return nil, output.Failure(output.API, "The detail response contained more than one resource.")
		default:
			row = response.Inventories[0]
		}
	}
	if !strings.EqualFold(row.Text("uuid"), uuid) {
		return nil, output.Failure(output.API, "The detail response UUID differs from the requested UUID.")
	}
	return row, nil
}

func (c *InventoryClient) Resolve(ctx context.Context, resource, identifier string, uuidOnly bool) (Inventory, error) {
	if uuidOnly || IsUUID(identifier) {
		return c.Get(ctx, resource, identifier)
	}
	if strings.TrimSpace(identifier) == "" {
		return nil, output.Failure(output.Usage, "A resource name or UUID is required.")
	}
	params := param.NewQueryParam()
	params.AddQ("name=" + identifier).Limit(2).ReplyWithCount(true)
	page, err := c.Page(ctx, resource, &params)
	if err != nil {
		return nil, err
	}
	if *page.Total > 1 || len(page.Items) > 1 {
		return nil, output.Failure(output.Conflict, "Multiple resources have that name. Supply the exact UUID.")
	}
	if len(page.Items) == 0 {
		return nil, output.Failure(output.NotFound, "The requested resource was not found.")
	}
	if *page.Total != 1 || page.Items[0].Text("name") != identifier {
		return nil, output.Failure(output.API, "The response did not identify the requested resource.")
	}
	return page.Items[0], nil
}

var uuid = regexp.MustCompile(`(?i)^(?:[a-f0-9]{32}|[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)

func IsUUID(value string) bool { return uuid.MatchString(value) }

func decodeDocument(document *jsonutils.JSONDict, target any) error {
	if document != nil {
		decoder := json.NewDecoder(strings.NewReader(document.String()))
		decoder.UseNumber()
		if err := decoder.Decode(target); err == nil {
			return nil
		}
	}
	return output.Failure(output.API, "The API returned an invalid inventory document.")
}

// UnmarshalJSON keeps integers exact for JSON, YAML and subsequent projection.
func (row *Inventory) UnmarshalJSON(data []byte) error {
	var fields map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&fields); err != nil {
		return err
	}
	normalizeNumbers(fields)
	*row = fields
	return nil
}

func normalizeNumbers(value any) any {
	switch value := value.(type) {
	case json.Number:
		if integer, err := value.Int64(); err == nil {
			return integer
		}
		if decimal, err := value.Float64(); err == nil {
			return decimal
		}
	case map[string]any:
		for field, data := range value {
			value[field] = normalizeNumbers(data)
		}
	case []any:
		for i, data := range value {
			value[i] = normalizeNumbers(data)
		}
	}
	return value
}

func classifySDKError(err error) error {
	switch {
	case errors.Is(err, sdkerrors.ErrInvalidAccessKey):
		return output.Failure(output.Auth, "Authentication or permission check failed.")
	case errors.Is(err, sdkerrors.ErrNotFound):
		return output.Failure(output.NotFound, "The API resource was not found.")
	}
	return nil
}
