package deep

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model"
)

// TestAWGEndpointConfig validates that marshalAWGEndpoint produces a config
// that contains a top-level "endpoints" array with a wireguard entry, and that
// the route final is "direct" (not "proxy"). This is the LX-specific schema
// that was verified on the real binary (see /tmp/awg_mixed.json).
func TestAWGEndpointConfig(t *testing.T) {
	node := model.NodeInfo{
		Protocol: "awg",
		Host:     "engage.cloudflareclient.com",
		Port:     "4500",
		Mode:     "awg2",
		Network:  "udp",
		Remark:   "dns=cloudflare;cps=static;c5=1",
	}

	data, err := marshalAWGEndpoint(node, 19981, 4500)
	if err != nil {
		t.Fatalf("marshalAWGEndpoint: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// endpoints must be present and be an array with exactly one wireguard entry.
	elems, ok := m["endpoints"].([]any)
	if !ok || len(elems) != 1 {
		t.Fatalf("endpoints: expected 1 element, got %v", m["endpoints"])
	}
	ep, ok := elems[0].(map[string]any)
	if !ok {
		t.Fatalf("endpoint not a map: %v", elems[0])
	}
	if ep["type"] != "wireguard" {
		t.Errorf("endpoint type = %v, want wireguard", ep["type"])
	}
	if ep["tag"] != "awg-ep" {
		t.Errorf("endpoint tag = %v, want awg-ep", ep["tag"])
	}

	// route.final must be "direct".
	route, ok := m["route"].(map[string]any)
	if !ok {
		t.Fatalf("route not a map: %v", m["route"])
	}
	if route["final"] != "direct" {
		t.Errorf("route.final = %v, want direct", route["final"])
	}

	// rules must route mixed-in to awg-ep.
	rules, ok := route["rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("route.rules: expected 1 rule, got %v", route["rules"])
	}
	rule, ok := rules[0].(map[string]any)
	if !ok {
		t.Fatalf("rule not a map: %v", rules[0])
	}
	if rule["outbound"] != "awg-ep" {
		t.Errorf("rule.outbound = %v, want awg-ep", rule["outbound"])
	}

	// outbounds must be only direct (no proxy outbound for AWG).
	outbounds, ok := m["outbounds"].([]any)
	if !ok || len(outbounds) != 1 {
		t.Fatalf("outbounds: expected 1, got %v", m["outbounds"])
	}
	ob, ok := outbounds[0].(map[string]any)
	if !ok {
		t.Fatalf("outbound not a map: %v", outbounds[0])
	}
	if ob["type"] != "direct" {
		t.Errorf("outbound type = %v, want direct", ob["type"])
	}

	// AWG fields must be present on the endpoint.
	for _, field := range []string{"jc", "jmin", "jmax", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "mtu", "private_key", "address"} {
		if _, ok := ep[field]; !ok {
			t.Errorf("endpoint missing field %q", field)
		}
	}

	// peers array must have the WARP peer.
	peers, ok := ep["peers"].([]any)
	if !ok || len(peers) != 1 {
		t.Fatalf("peers: expected 1, got %v", ep["peers"])
	}
	peer, ok := peers[0].(map[string]any)
	if !ok {
		t.Fatalf("peer not a map: %v", peers[0])
	}
	if peer["address"] != "engage.cloudflareclient.com" {
		t.Errorf("peer.address = %v, want engage.cloudflareclient.com", peer["address"])
	}
	if peer["port"].(float64) != 4500 {
		t.Errorf("peer.port = %v, want 4500", peer["port"])
	}

	// i1 must be present (C5=1 → junk packets enabled).
	if _, ok := ep["i1"]; !ok {
		t.Errorf("endpoint missing i1 (C5=1 should enable junk packets)")
	}

	// The raw JSON must contain the warp peer public key.
	if !strings.Contains(string(data), warpPeerPublicKey) {
		t.Errorf("config missing warpPeerPublicKey")
	}
}

// TestMarshalSingBoxConfigAWGBranch verifies that MarshalSingBoxConfig
// dispatches to the AWG endpoint builder for awg protocol nodes.
func TestMarshalSingBoxConfigAWGBranch(t *testing.T) {
	node := model.NodeInfo{
		Protocol: "awg",
		Host:     "engage.cloudflareclient.com",
		Port:     "1701",
		Mode:     "awg3",
		Network:  "udp",
		Remark:   "dns=google;cps=sip;c5=0",
	}

	data, err := MarshalSingBoxConfig(node, 19982)
	if err != nil {
		t.Fatalf("MarshalSingBoxConfig(awg): %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// AWG branch: endpoints present, no proxy outbound.
	if _, has := m["endpoints"]; !has {
		t.Errorf("AWG branch: expected top-level 'endpoints'")
	}
	outbounds, _ := m["outbounds"].([]any)
	for _, o := range outbounds {
		om, ok := o.(map[string]any)
		if !ok {
			continue
		}
		if om["type"] == "mixed" || om["type"] == "vless" || om["type"] == "shadowsocks" {
			t.Errorf("AWG branch: unexpected outbound %v", om["type"])
		}
	}
}
