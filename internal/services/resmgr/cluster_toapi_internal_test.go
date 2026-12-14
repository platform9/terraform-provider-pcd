// Copyright (c) Platform9 Systems, Inc.
// SPDX-License-Identifier: MPL-2.0

package resmgr

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// resmgr stores whatever it is sent and applies defaults only to absent keys,
// so an unconfigured leaf must be omitted from the request body — never sent
// as a Go zero value, which the server would persist as "" / 0 and echo back
// forever as the "server value".
func TestClusterToAPI_OmitsUnconfiguredRebalancingLeaves(t *testing.T) {
	r := &clusterResource{}
	var diags diag.Diagnostics
	partial, _ := types.ObjectValue(rebalanceAttrTypes, map[string]attr.Value{
		"enabled": types.BoolValue(false), "rebalancing_strategy": types.StringNull(), "rebalancing_frequency_mins": types.Int64Null()})
	m := clusterModel{Name: types.StringValue("c"), AutoResourceRebalancing: partial,
		VMHighAvailability: types.ObjectNull(haAttrTypes), GPU: types.ObjectNull(clusterGPUAttrTypes), CPU: types.ObjectNull(clusterCPUAttrTypes)}
	b, _ := json.Marshal(r.toAPI(context.Background(), &m, &diags))
	body := string(b)
	if strings.Contains(body, "rebalancingStrategy") || strings.Contains(body, "rebalancingFrequencyMins") {
		t.Fatalf("unconfigured leaves must be ABSENT from the body, got: %s", body)
	}
	if !strings.Contains(body, `"autoResourceRebalancing":{"enabled":false}`) {
		t.Fatalf("expected enabled-only rebalancing object, got: %s", body)
	}
	// Every group must still be present: resmgr answers 500 to a missing group.
	for _, k := range []string{"vmHighAvailability", "autoResourceRebalancing", "gpu", "cpu"} {
		if !strings.Contains(body, `"`+k+`"`) {
			t.Fatalf("group %q must always be sent, got: %s", k, body)
		}
	}
}

func TestClusterToAPI_SendsConfiguredRebalancingLeaves(t *testing.T) {
	r := &clusterResource{}
	var diags diag.Diagnostics
	full, _ := types.ObjectValue(rebalanceAttrTypes, map[string]attr.Value{
		"enabled": types.BoolValue(true), "rebalancing_strategy": types.StringValue("vm_workload_consolidation"), "rebalancing_frequency_mins": types.Int64Value(20)})
	m := clusterModel{Name: types.StringValue("c"), AutoResourceRebalancing: full,
		VMHighAvailability: types.ObjectNull(haAttrTypes), GPU: types.ObjectNull(clusterGPUAttrTypes), CPU: types.ObjectNull(clusterCPUAttrTypes)}
	b, _ := json.Marshal(r.toAPI(context.Background(), &m, &diags))
	want := `"autoResourceRebalancing":{"enabled":true,"rebalancingStrategy":"vm_workload_consolidation","rebalancingFrequencyMins":20}`
	if !strings.Contains(string(b), want) {
		t.Fatalf("configured leaves must all be sent\n got:  %s\n want: …%s…", b, want)
	}
}

// gpuObject is a gpu value of the cluster model.
func gpuObject(enabled bool, mode types.String) types.Object {
	return types.ObjectValueMust(clusterGPUAttrTypes, map[string]attr.Value{
		"enabled": types.BoolValue(enabled),
		"mode":    mode,
	})
}

// A gpu mode the plan does not hold must be absent from the body, whichever way
// the plan lacks it: since PCD 2026.12 resmgr answers 400 to "mode": "", and an
// absent key leaves the mode to resmgr (see clusterGPUAPI). The gpu group
// itself is still sent, because older releases fail without it.
func TestClusterToAPI_OmitsEmptyGPUMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		gpu  types.Object
		want string
	}{
		{"unknown object, a create without a gpu block", types.ObjectUnknown(clusterGPUAttrTypes), `{"enabled":false}`},
		{"null object", types.ObjectNull(clusterGPUAttrTypes), `{"enabled":false}`},
		{"unknown mode, a block that sets only enabled", gpuObject(true, types.StringUnknown()), `{"enabled":true}`},
		{"null mode", gpuObject(false, types.StringNull()), `{"enabled":false}`},
		{"empty mode, as earlier versions saved it", gpuObject(false, types.StringValue("")), `{"enabled":false}`},
		{"passthrough", gpuObject(false, types.StringValue("passthrough")), `{"enabled":false,"mode":"passthrough"}`},
		{"vgpu", gpuObject(true, types.StringValue("vgpu")), `{"enabled":true,"mode":"vgpu"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			m := clusterModel{Name: types.StringValue("c"), GPU: tc.gpu,
				VMHighAvailability:      types.ObjectNull(haAttrTypes),
				AutoResourceRebalancing: types.ObjectNull(rebalanceAttrTypes),
				CPU:                     types.ObjectNull(clusterCPUAttrTypes)}
			b, err := json.Marshal((&clusterResource{}).toAPI(context.Background(), &m, &diags))
			if err != nil || diags.HasError() {
				t.Fatalf("building the body: %v %v", err, diags)
			}
			// The gpu group is compared whole: the cpu group has a mode key too.
			var body struct {
				GPU json.RawMessage `json:"gpu"`
			}
			if err := json.Unmarshal(b, &body); err != nil {
				t.Fatalf("decoding the body: %v", err)
			}
			if string(body.GPU) != tc.want {
				t.Fatalf("gpu group = %s, want %s (body %s)", body.GPU, tc.want, b)
			}
		})
	}
}

// strictGPUMode answers a cluster write as resmgr does since PCD 2026.12: 400
// for a gpu.mode that is present and is neither passthrough nor vgpu, and
// then's answer otherwise. It appends the gpu group of every body to sent.
func strictGPUMode(t *testing.T, sent *[]string, then http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			GPU json.RawMessage `json:"gpu"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding the %s body: %v", r.Method, err)
		}
		*sent = append(*sent, string(body.GPU))
		var gpu struct {
			Mode *string `json:"mode"`
		}
		if len(body.GPU) > 0 {
			if err := json.Unmarshal(body.GPU, &gpu); err != nil {
				t.Errorf("decoding the gpu group: %v", err)
			}
		}
		if gpu.Mode != nil && *gpu.Mode != "passthrough" && *gpu.Mode != "vgpu" {
			reply(http.StatusBadRequest, `{"message":"gpu.mode must be \"passthrough\" or \"vgpu\""}`)(w, r)
			return
		}
		then(w, r)
	}
}

// clusterWithGPU is cluster-1 as resmgr reports it with the given gpu group.
func clusterWithGPU(gpu string) string {
	return `{"name": "cluster-1", "vmHighAvailability": {"enabled": false},
		"autoResourceRebalancing": {"enabled": false, "rebalancingFrequencyMins": 10},
		"gpu": ` + gpu + `, "cpu": {"mode": null, "model": null}}`
}

// A create whose config has no gpu block used to send gpu.mode "", which resmgr
// refuses since PCD 2026.12 with 400. The create must send the gpu group
// without a mode and take the mode resmgr then reports.
func TestClusterCreateSendsNoEmptyGPUMode(t *testing.T) {
	t.Parallel()
	var sent []string
	routes := clusterRoutes()
	routes["POST "+clustersPath] = strictGPUMode(t, &sent, reply(http.StatusCreated, ""))
	routes["GET "+clusterPath] = reply(http.StatusOK, clusterWithGPU(`{"enabled": false, "mode": "passthrough"}`))
	r := &clusterResource{config: newRoutedResmgr(t, routes).config}

	resp := runCreate(r, clusterPlan(t, r))
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if want := []string{`{"enabled":false}`}; !slices.Equal(sent, want) {
		t.Fatalf("create sent the gpu group %v, want %v", sent, want)
	}
	if !resp.State.Raw.IsFullyKnown() {
		t.Fatalf("create state holds unknown values, which Terraform refuses: %v", resp.State.Raw)
	}
	want := gpuObject(false, types.StringValue("passthrough"))
	if got := clusterRow(t, resp.State); !got.GPU.Equal(want) {
		t.Fatalf("create state gpu = %s, want %s: the mode resmgr reports", got.GPU, want)
	}
}

// A gpu block that sets only enabled plans the mode unknown. The create must
// send the group without a mode and fill the leaf from what resmgr reports: an
// unknown value left in state is one Terraform refuses.
func TestClusterCreateFillsUnsetGPUMode(t *testing.T) {
	t.Parallel()
	var sent []string
	routes := clusterRoutes()
	routes["POST "+clustersPath] = strictGPUMode(t, &sent, reply(http.StatusCreated, ""))
	routes["GET "+clusterPath] = reply(http.StatusOK, clusterWithGPU(`{"enabled": true, "mode": "passthrough"}`))
	r := &clusterResource{config: newRoutedResmgr(t, routes).config}

	// clusterPlan, with gpu = { enabled = true } in the config.
	plan := clusterModel{
		Name:                    types.StringValue(clusterName),
		VMHighAvailability:      types.ObjectUnknown(haAttrTypes),
		AutoResourceRebalancing: rb(types.BoolValue(false), types.StringUnknown(), types.Int64Unknown()),
		GPU:                     gpuObject(true, types.StringUnknown()),
		CPU:                     types.ObjectUnknown(clusterCPUAttrTypes),
	}
	resp := runCreate(r, newPlan(t, schemaOf(t, r), &plan))
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if want := []string{`{"enabled":true}`}; !slices.Equal(sent, want) {
		t.Fatalf("create sent the gpu group %v, want %v", sent, want)
	}
	if !resp.State.Raw.IsFullyKnown() {
		t.Fatalf("create state holds unknown values, which Terraform refuses: %v", resp.State.Raw)
	}
	want := gpuObject(true, types.StringValue("passthrough"))
	if got := clusterRow(t, resp.State); !got.GPU.Equal(want) {
		t.Fatalf("create state gpu = %s, want %s: enabled as configured, the mode resmgr reports", got.GPU, want)
	}
}

// A config that sets mode = "" plans a known "". It is left out of the request
// like every other empty mode, and resmgr may then report the mode it chose.
// State must keep the planned value all the same, after the create and after a
// refresh: a different value after the apply is an inconsistent result to
// Terraform, and one after a refresh is a diff on every plan.
func TestClusterCreateKeepsPlannedEmptyGPUMode(t *testing.T) {
	t.Parallel()
	var sent []string
	routes := clusterRoutes()
	routes["POST "+clustersPath] = strictGPUMode(t, &sent, reply(http.StatusCreated, ""))
	routes["GET "+clusterPath] = reply(http.StatusOK, clusterWithGPU(`{"enabled": false, "mode": "passthrough"}`))
	r := &clusterResource{config: newRoutedResmgr(t, routes).config}

	// clusterPlan, with gpu = { enabled = false, mode = "" } in the config.
	plan := clusterModel{
		Name:                    types.StringValue(clusterName),
		VMHighAvailability:      types.ObjectUnknown(haAttrTypes),
		AutoResourceRebalancing: rb(types.BoolValue(false), types.StringUnknown(), types.Int64Unknown()),
		GPU:                     gpuDisabled,
		CPU:                     types.ObjectUnknown(clusterCPUAttrTypes),
	}
	createResp := runCreate(r, newPlan(t, schemaOf(t, r), &plan))
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create: %v", createResp.Diagnostics)
	}
	if want := []string{`{"enabled":false}`}; !slices.Equal(sent, want) {
		t.Fatalf("create sent the gpu group %v, want %v", sent, want)
	}
	if got := clusterRow(t, createResp.State); !got.GPU.Equal(gpuDisabled) {
		t.Fatalf("create state gpu = %s, want the planned %s", got.GPU, gpuDisabled)
	}

	readResp := runRead(r, createResp.State)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("refresh: %v", readResp.Diagnostics)
	}
	if got := clusterRow(t, readResp.State); !got.GPU.Equal(gpuDisabled) {
		t.Fatalf("refreshed gpu = %s, want %s: the value the config sets", got.GPU, gpuDisabled)
	}
}

// A cluster created by a version that sent the empty mode holds
// gpu = { enabled = false, mode = "" } in state, and a config without a gpu
// block plans that value again on every update. The update must not send the
// empty mode either, and must leave the block in state as it was, so that the
// next plan shows no change.
func TestClusterUpdateSendsNoEmptyGPUModeFromState(t *testing.T) {
	t.Parallel()
	var sent []string
	routes := clusterRoutes()
	routes["PUT "+clusterPath] = strictGPUMode(t, &sent, reply(http.StatusOK, ""))
	r := &clusterResource{config: newRoutedResmgr(t, routes).config}
	s := schemaOf(t, r)

	prior := clusterModel{
		Name:                    types.StringValue(clusterName),
		VMHighAvailability:      types.ObjectValueMust(haAttrTypes, map[string]attr.Value{"enabled": types.BoolValue(false)}),
		AutoResourceRebalancing: serverDisabled,
		GPU:                     gpuDisabled,
		CPU: types.ObjectValueMust(clusterCPUAttrTypes, map[string]attr.Value{
			"mode":  types.StringNull(),
			"model": types.StringNull(),
		}),
	}
	// VM high availability turned on; the gpu value is the one state holds.
	planned := prior
	planned.VMHighAvailability = types.ObjectValueMust(haAttrTypes, map[string]attr.Value{"enabled": types.BoolValue(true)})

	resp := runUpdate(r, newPlan(t, s, &planned), newState(t, s, &prior))
	if resp.Diagnostics.HasError() {
		t.Fatalf("update: %v", resp.Diagnostics)
	}
	if want := []string{`{"enabled":false}`}; !slices.Equal(sent, want) {
		t.Fatalf("update sent the gpu group %v, want %v", sent, want)
	}
	if got := clusterRow(t, resp.State); !got.GPU.Equal(gpuDisabled) {
		t.Fatalf("update state gpu = %s, want %s: unchanged, so the next plan is empty", got.GPU, gpuDisabled)
	}
}

// An imported cluster holds only its name, so its first read takes every block
// from resmgr. A gpu.mode resmgr reports as null, or leaves out, must read as
// "", the value earlier versions saved for it: a null leaf would give those
// clusters a different state after an import or a refresh.
func TestClusterReadTakesAbsentGPUModeAsEmpty(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		gpu  string
		want types.Object
	}{
		{"null mode", `{"enabled": false, "mode": null}`, gpuDisabled},
		{"no mode", `{"enabled": false}`, gpuDisabled},
		{"empty mode", `{"enabled": false, "mode": ""}`, gpuDisabled},
		{"passthrough", `{"enabled": false, "mode": "passthrough"}`, gpuObject(false, types.StringValue("passthrough"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			routes := clusterRoutes()
			routes["GET "+clusterPath] = reply(http.StatusOK, clusterWithGPU(tc.gpu))
			r := &clusterResource{config: newRoutedResmgr(t, routes).config}

			imported := clusterModel{
				Name:                    types.StringValue(clusterName),
				VMHighAvailability:      types.ObjectNull(haAttrTypes),
				AutoResourceRebalancing: types.ObjectNull(rebalanceAttrTypes),
				GPU:                     types.ObjectNull(clusterGPUAttrTypes),
				CPU:                     types.ObjectNull(clusterCPUAttrTypes),
			}
			resp := runRead(r, newState(t, schemaOf(t, r), &imported))
			if resp.Diagnostics.HasError() {
				t.Fatalf("read: %v", resp.Diagnostics)
			}
			if got := clusterRow(t, resp.State); !got.GPU.Equal(tc.want) {
				t.Fatalf("read state gpu = %s, want %s", got.GPU, tc.want)
			}
		})
	}
}
