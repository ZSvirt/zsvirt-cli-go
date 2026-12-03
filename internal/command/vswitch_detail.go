package command

import (
	"context"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type vSwitchUplink struct {
	Status     string `json:"status" yaml:"status"`
	Mode       string `json:"bondingMode,omitempty" yaml:"bondingMode,omitempty"`
	HashPolicy string `json:"bondingHashPolicy,omitempty" yaml:"bondingHashPolicy,omitempty"`
}

func (o *options) describeVSwitch() *cobra.Command {
	cmd := &cobra.Command{Use: "vswitch <uuid>", Short: "Show an exact vSwitch, its port groups and uplink bonding", Args: cobra.ExactArgs(1)}
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for vSwitch and relationship lookups")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		id := args[0]
		if !management.IsUUID(id) || *timeout <= 0 {
			return output.Failure(output.Usage, "vSwitch detail requires an exact UUID and a positive request timeout.")
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		row, err := resolveNativeSwitch(ctx, client, id, true)
		if err != nil {
			return err
		}
		clusters, err := switchClusters(row)
		if err != nil {
			return err
		}
		backing, err := readSwitchBacking(ctx, client, row)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(backing))
		for id := range backing {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		l2Groups := make([]management.Inventory, 0, len(ids))
		for _, id := range ids {
			l2Groups = append(l2Groups, management.Inventory{
				"uuid": id, "attachedClusterUuids": append([]string{}, backing[id]...),
				"matchesSwitchClusters": slices.Equal(clusters, backing[id]),
			})
		}
		l3Groups, err := describeVSwitchPortGroups(ctx, client, row, backing)
		if err != nil {
			return err
		}
		uplink, err := readVSwitchUplink(ctx, client, row.Text("uuid"), row.Text("physicalInterface"))
		if output.Describe(err).Code == output.Auth {
			uplink = vSwitchUplink{Status: "restricted"}
		} else if err != nil {
			return err
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		resource := simpleListRow(row, management.VSwitches, vSwitchColumns)
		resource["attachedClusterUuids"] = append([]string{}, clusters...)
		detail := map[string]any{
			"kind": "vswitch", "resource": resource, "uplink": uplink,
			"related": map[string][]management.Inventory{"l2PortGroups": l2Groups, "portGroups": l3Groups},
		}
		return o.print(cmd, detail, func(w io.Writer) error { return output.YAML(w, detail) })
	}
	return cmd
}

func describeVSwitchPortGroups(ctx context.Context, client *management.InventoryClient, row management.Inventory, backing map[string][]string) ([]management.Inventory, error) {
	id, zone := row.Text("uuid"), row.Text("zoneUuid")
	groups, err := queryScopedRows(ctx, client, management.PortGroups, "vSwitchUuid="+id)
	if err != nil {
		return nil, err
	}
	result := make([]management.Inventory, 0, len(groups))
	for _, group := range groups {
		groupID, l2 := group.Text("uuid"), strings.ToLower(group.Text("l2NetworkUuid"))
		if _, ok := backing[l2]; !ok || group.Text("type") != "portGroup" ||
			!strings.EqualFold(group.Text("vSwitchUuid"), id) || !strings.EqualFold(group.Text("zoneUuid"), zone) ||
			strings.EqualFold(groupID, l2) || strings.EqualFold(groupID, id) {
			return nil, output.Failure(output.Conflict, "A port group has a different identity, parent, zone or backing L2 network.")
		}
		result = append(result, simpleListRow(group, management.PortGroups, portGroupColumns))
	}
	return result, nil
}

func readVSwitchUplink(ctx context.Context, client *management.InventoryClient, id, iface string) (vSwitchUplink, error) {
	const prefix = "uplink::bonding::"
	params := param.NewQueryParam()
	params.AddQ("resourceUuid=" + id).AddQ("resourceType=L2NetworkVO").AddQ("tag~=" + prefix + "%").Limit(2).ReplyWithCount(true)
	page, err := client.Page(ctx, management.SystemTags, &params)
	if err != nil {
		return vSwitchUplink{}, err
	}
	if *page.Total != len(page.Items) || len(page.Items) > 1 {
		return vSwitchUplink{}, output.Failure(output.Conflict, "The vSwitch bonding tag query returned conflicting records.")
	}
	if len(page.Items) == 0 {
		if iface == "" {
			return vSwitchUplink{Status: "unconfigured"}, nil
		}
		return vSwitchUplink{Status: "missing"}, nil
	}
	tag := page.Items[0]
	if !strings.EqualFold(tag.Text("resourceUuid"), id) || tag.Text("resourceType") != "L2NetworkVO" {
		return vSwitchUplink{}, output.Failure(output.Conflict, "The bonding tag belongs to a different L2 resource.")
	}
	value := tag.Text("tag")
	mode, policy, err := vSwitchBonding(iface, []string{value})
	if err != nil || value != prefix+mode+"::"+policy {
		return vSwitchUplink{}, output.Failure(output.Conflict, "The switch and bonding tag report inconsistent uplink settings.")
	}
	return vSwitchUplink{Status: "configured", Mode: mode, HashPolicy: policy}, nil
}
