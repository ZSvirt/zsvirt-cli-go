package query

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func Run(ctx context.Context, client *management.InventoryClient, resource string, params *param.QueryParam, all bool, start, limit int) (management.Page, error) {
	if !all || params.Get("count") == "true" {
		return client.Page(ctx, resource, params)
	}
	if limit == 0 {
		limit = 100
	}
	params.Limit(limit).ReplyWithCount(true)
	if params.Get("sort") == "" {
		params.Sort("+" + management.IdentityField(resource))
	}
	result := management.Page{Items: []management.Inventory{}}
	seen := map[string]bool{}
	for {
		page, err := client.Page(ctx, resource, params.Start(start))
		if err != nil {
			return management.Page{}, err
		}
		if len(page.Items) > limit || len(page.Items) > int(^uint(0)>>1)-start {
			return management.Page{}, output.Failure(output.API, "The server exceeded the requested page bounds.")
		}
		if result.Total != nil && *result.Total != *page.Total || len(page.Items) > 0 && start+len(page.Items) > *page.Total {
			return management.Page{}, output.Failure(output.API, "The server returned inconsistent pagination totals.")
		}
		for _, row := range page.Items {
			if id := management.InventoryKey(resource, row); id != "" {
				if seen[id] {
					return management.Page{}, output.Failure(output.API, "The server repeated a resource across pages.")
				}
				seen[id] = true
			}
		}
		result.Items = append(result.Items, page.Items...)
		result.Total = page.Total
		start += len(page.Items)
		if start >= *page.Total {
			return result, nil
		}
		if len(page.Items) == 0 {
			return management.Page{}, output.Failure(output.API, "The server returned an empty page before reaching the total.")
		}
	}
}
