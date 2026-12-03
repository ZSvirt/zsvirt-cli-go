package command

import (
	"context"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const virtualRouterColumns = "name uuid zoneUuid clusterUuid hostUuid managementNetworkUuid defaultRouteL3NetworkUuid applianceVmType state status haStatus description"
const vrouterRouteTableColumns = "name uuid type description createDate lastOpDate"

func (o *options) describeVirtualRouter() *cobra.Command {
	cmd := &cobra.Command{Use: "virtual-router <uuid>", Short: "Describe a virtual router and its attached route tables", Args: cobra.ExactArgs(1)}
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for router and attached route table queries")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		id := args[0]
		if !management.IsUUID(id) || *timeout <= 0 {
			return output.Failure(output.Usage, "Specify an exact virtual-router UUID and a positive timeout.")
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
		router, err := client.Get(ctx, management.VirtualRouters, id)
		if err != nil {
			return err
		}
		refs, err := queryScopedRows(ctx, client, management.VRouterRouteTableRefs, "virtualRouterVmUuid="+id)
		if err != nil {
			return err
		}
		tables := make([]management.Inventory, 0, len(refs))
		for _, ref := range refs {
			if !strings.EqualFold(ref.Text("virtualRouterVmUuid"), id) {
				return output.Failure(output.API, "The route table reference does not identify the selected virtual router.")
			}
			table, err := client.Get(ctx, management.VRouterRouteTables, ref.Text("routeTableUuid"))
			if err != nil {
				return err
			}
			tables = append(tables, simpleListRow(table, management.VRouterRouteTables, strings.Fields(vrouterRouteTableColumns)))
		}
		detail := map[string]any{
			"kind":     "virtual-router",
			"resource": simpleListRow(router, management.VirtualRouters, strings.Fields(virtualRouterColumns)),
			"related":  map[string][]management.Inventory{"routeTables": tables},
		}
		return o.print(cmd, detail, func(w io.Writer) error { return output.YAML(w, detail) })
	}
	return cmd
}
