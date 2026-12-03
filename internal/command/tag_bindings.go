package command

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/query"
)

var portGroupTagResourceTypes = []string{"L3NetworkVO", "PortGroupVO"}

func validateTagInputs(ids []string, tags param.BaseParam) error {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		key := strings.ToLower(id)
		if !management.IsUUID(id) || seen[key] {
			return output.Failure(output.Usage, "Use distinct exact UUIDs for existing tags.")
		}
		seen[key] = true
	}
	for _, values := range [][]string{tags.UserTags, tags.SystemTags} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return output.Failure(output.Usage, "Tag values cannot be blank.")
			}
		}
	}
	return nil
}

func verifyResourceTagBindings(ctx context.Context, client *management.InventoryClient, id string, resourceTypes, patterns, tags []string) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		params := param.NewQueryParam()
		params.AddQ("resourceUuid=" + id)
		if len(resourceTypes) == 1 {
			params.AddQ("resourceType=" + resourceTypes[0])
		}
		page, err := query.Run(ctx, client, management.UserTags, &params, true, 0, 0)
		if err != nil {
			return err
		}
		boundPatterns := make(map[string]bool, len(page.Items))
		boundValues := make(map[string]bool, len(page.Items))
		for _, row := range page.Items {
			if !slices.Contains(resourceTypes, row.Text("resourceType")) || !strings.EqualFold(row.Text("resourceUuid"), id) {
				return output.Failure(output.API, "The tag query returned a different resource identity.")
			}
			if pattern := row.Text("tagPatternUuid"); pattern != "" {
				boundPatterns[strings.ToLower(pattern)] = true
			} else {
				boundValues[row.Text("tag")] = true
			}
		}
		if slices.ContainsFunc(tags, func(tag string) bool { return !boundValues[tag] }) {
			return output.Failure(output.Conflict, "A requested user tag is missing from the selected resource.")
		}
		if !slices.ContainsFunc(patterns, func(id string) bool { return !boundPatterns[strings.ToLower(id)] }) {
			return nil
		}
		// The service enqueues attachments to tag patterns after creating user tags.
		select {
		case <-ctx.Done():
			return contextFailure(ctx)
		case <-ticker.C:
		}
	}
}
