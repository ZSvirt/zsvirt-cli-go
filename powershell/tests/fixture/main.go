// The fixture is a synthetic zsvirt process for offline PowerShell contract tests.
package main

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

const one = "10000000000000000000000000000001"
const two = "10000000000000000000000000000002"
const three = "10000000000000000000000000000003"
const cluster = "20000000000000000000000000000001"
const host = "30000000000000000000000000000001"
const disk = "40000000000000000000000000000001"
const nic = "50000000000000000000000000000001"
const network = "60000000000000000000000000000001"

type object = map[string]any

func main() {
	args := os.Args[1:]
	config := os.Getenv("ZSVIRT_CONFIG")
	logPath := os.Getenv("EPIC5_FIXTURE_LOG")
	fault := os.Getenv("EPIC5_FIXTURE_FAULT")
	stdin, _ := io.ReadAll(os.Stdin)
	if logPath != "" {
		file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(1)
		}
		_ = json.NewEncoder(file).Encode(object{
			"args": args, "config": config, "stdinValid": string(stdin) == "synthetic-credential",
			"scrubbed": os.Getenv("ZSVIRT_ACCESS_KEY_SECRET") == "",
		})
		_ = file.Close()
	}
	if slices.Contains(args, "version") {
		printJSON(object{"version": "0.1.0", "commit": "fixture"})
		return
	}
	if slices.Contains(args, "login") {
		if string(stdin) != "synthetic-credential" || !slices.Contains(args, "--no-switch") {
			fail(3, "authentication_failed")
		}
		server := args[len(args)-1]
		if err := os.WriteFile(config, []byte(server), 0600); err != nil {
			os.Exit(1)
		}
		printJSON(object{"context": value(args, "--context-name"), "endpoint": server})
		return
	}
	server, err := os.ReadFile(config)
	if err != nil || value(args, "--context") == "" {
		fail(3, "authentication_failed")
	}
	if slices.Contains(args, "logout") {
		printJSON(object{"context": value(args, "--context"), "action": "logout"})
		return
	}
	if slices.Contains(args, "monitor") && slices.Contains(args, "usage") {
		if value(args, "--section") != "load" {
			fail(2, "invalid_arguments")
		}
		printJSON(object{"load": object{"connectedHosts": 1, "sampledHosts": 0, "cpuPercent": nil, "memoryPercent": nil}})
		return
	}
	if index := slices.Index(args, "get"); index >= 0 {
		kind := args[index+1]
		rows := []object{}
		switch kind {
		case "instances":
			for i, id := range []string{one, two, three} {
				name := []string{"alpha", "beta", "literal*"}[i]
				state := "Stopped"
				if _, err := os.Stat(config + "." + id); err == nil {
					state = "Running"
				}
				rows = append(rows, object{"uuid": id, "name": name, "state": state, "cpuNum": i + 1, "memorySizeBytes": []any{nil, 0, 2147483648}[i]})
			}
		case "clusters":
			rows = append(rows, object{"uuid": cluster, "name": "compute", "state": "Enabled", "architecture": "x86_64"})
		case "hosts":
			rows = append(rows, object{"uuid": host, "name": "host", "clusterUuid": cluster, "status": "Connected", "cpuCount": 8})
		case "disks":
			if value(args, "--vm") == "" {
				fail(2, "invalid_arguments")
			}
			rows = append(rows, object{"uuid": disk, "name": "root", "vmInstanceUuid": value(args, "--vm"), "sizeBytes": 8589934592, "actualSizeBytes": 0})
		case "nics":
			if value(args, "--vm") == "" {
				fail(2, "invalid_arguments")
			}
			rows = append(rows, object{"uuid": nic, "vmInstanceUuid": value(args, "--vm"), "l3NetworkUuid": network, "mac": "02:00:00:00:00:04", "ip": "192.0.2.34"})
		default:
			fail(2, "invalid_arguments")
		}
		selected := make([]object, 0, len(rows))
		for _, row := range rows {
			match := true
			for i, arg := range args {
				if arg == "-q" && len(args) > i+1 {
					key, val, ok := strings.Cut(args[i+1], "=")
					if !ok || row[key] != val {
						match = false
					}
				}
			}
			if match {
				projected := object{}
				for _, field := range strings.Split(value(args, "--fields"), ",") {
					projected[field] = row[field]
				}
				selected = append(selected, projected)
			}
		}
		printJSON(selected)
		return
	}
	if index := slices.Index(args, "describe"); index >= 0 && args[index+1] == "nic" {
		printJSON(object{
			"kind": "nic", "resource": object{"uuid": nic, "vmInstanceUuid": one, "l3NetworkUuid": network},
			"binding": object{"status": "resolved", "l3NetworkUuid": network, "portGroupUuid": network},
			"related": object{"portGroup": object{"uuid": network, "name": "tenant-network"}},
		})
		return
	}
	if index := slices.Index(args, "start"); index >= 0 {
		id := args[index+1]
		if !slices.Contains(args, "--yes") || !slices.Contains(args, "--uuid-only") || value(args, "--request-timeout") == "" {
			fail(2, "invalid_arguments")
		}
		if fault == "start-denied" {
			fail(3, "authentication_failed")
		}
		if err := os.WriteFile(config+"."+id, nil, 0600); err != nil {
			os.Exit(1)
		}
		if fault == "start-unknown" {
			fail(6, "timeout")
		}
		printJSON(object{"operation": "start", "items": []object{{"uuid": id, "status": "succeeded"}}})
		return
	}
	if index := slices.Index(args, "wait"); index >= 0 {
		if fault == "wait-slow" {
			time.Sleep(4 * time.Second)
		}
		printJSON(object{"resourceType": "instance", "uuid": args[index+2], "state": value(args, "--for"), "name": string(server)})
		return
	}
	fail(2, "invalid_arguments")
}

func value(args []string, flag string) string {
	index := slices.Index(args, flag)
	if index >= 0 && index+1 < len(args) {
		return args[index+1]
	}
	return ""
}

func printJSON(value any) {
	_ = json.NewEncoder(os.Stdout).Encode(value)
}

func fail(exit int, code string) {
	_ = json.NewEncoder(os.Stderr).Encode(object{"error": object{"exitCode": exit, "code": code, "phase": "submit", "message": "synthetic secret echo"}})
	os.Exit(exit)
}
