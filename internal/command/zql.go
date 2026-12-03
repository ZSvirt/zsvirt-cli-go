package command

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) zqlCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "zql <statement>",
		Short: "Run read-only ZQL and print the JSON result sets",
		Args:  cobra.ExactArgs(1),
	}
	var format string
	cmd.Flags().StringVarP(&format, "output", "o", "json", "Output format (json)")
	timeout := cmd.Flags().Duration("request-timeout", 2*time.Minute, "Deadline for the ZQL request")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if format != "json" || *timeout <= 0 || !readOnlyZQL(args[0]) {
			return output.Failure(output.Usage, "ZQL requires read-only query, count, sum or search statements, JSON output and a positive timeout. Nested API calls are unsupported.")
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
		reply, err := client.ZQL(ctx, args[0])
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), "json", reply, nil)
	}
	return cmd
}

// Gate statement entry points and nested API calls. The service parses the query.
// ZQL identifiers are ASCII. A single-quoted string escapes a quote by doubling it.
func readOnlyZQL(statement string) bool {
	statement = strings.Trim(statement, " \t\r\n")
	if statement == "" {
		return false
	}
	start := true
	for i := 0; i < len(statement); {
		ch := statement[i]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			i++
			continue
		}
		if zqlIdentifier(ch) {
			from := i
			for i++; i < len(statement) && zqlIdentifier(statement[i]); i++ {
			}
			word := strings.ToLower(statement[from:i])
			if word == "getapi" {
				return false
			}
			if start {
				switch word {
				case "query", "count", "sum", "search":
					tail := strings.TrimLeft(statement[i:], " \t\r\n")
					if tail == "" || len(tail) == len(statement)-i || tail[0] == ';' {
						return false
					}
					start = false
				default:
					return false
				}
			}
			continue
		}
		if start {
			return false
		}
		switch ch {
		case ';':
			start = true
			i++
		case '\'', '"':
			next, ok := zqlQuotedEnd(statement, i)
			if !ok {
				return false
			}
			i = next
		default:
			i++
		}
	}
	return true
}

func zqlIdentifier(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_'
}

func zqlQuotedEnd(statement string, offset int) (int, bool) {
	quote := statement[offset]
	for i := offset + 1; i < len(statement); i++ {
		if statement[i] != quote {
			continue
		}
		if quote == '\'' && i+1 < len(statement) && statement[i+1] == '\'' {
			i++
			continue
		}
		return i + 1, true
	}
	return 0, false
}
