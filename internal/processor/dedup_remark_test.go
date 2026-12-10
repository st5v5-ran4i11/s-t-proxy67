package processor

import "testing"

// Регрессия: строки пулов записываются как raw + "#" + remark (cleanPoolLine).
// Fingerprint для vmess://base64 с #remark должен извлекать host:port из
// base64-плезы (JSON: add/port), иначе mergeFiles тихо дропает строку
// (IsUnique("") == false) и union-файлы теряют ноды.
func TestFingerprintPoolLineWithRemark(t *testing.T) {
	// Реальные строки из output/full/*.txt (remark после #).
	lines := map[string]string{
		"vmess with remark": "vmess://eyJ2IjoiMiIsInBzIjoiQZYycmF5TkdWUE4gPiDaqdin2YbZgduM2q8g2LHYp9uM2q/Yp9mGIiwiYWRkIjoiMTcyLjIzNi4yNTIuMTYyIiwicG9ydCI6IjQ0MyIsImlkIjoiYTdlMjY1NDUtMGZiOC00ZDUwLTk0YmMtMzc0MGQ1N2EzM2U4IiwiYWlkIjoiMCIsInNjeSI6ImF1dG8iLCJuZXQiOiJ0Y3AiLCJ0eXBlIjoibm9uZSIsImhvc3QiOiIiLCJwYXRoIjoiLyIsInRscyI6IiIsInNuaSI6IiIsImFscG4iOiIiLCJmcCI6IiIsImluc2VjdXJlIjoiIiwicGNzIjoiIiwidmNuIjoiIiwiZWNoIjoiIiwicXF2IjoiIn0=#TEST-remark",
		"vless with remark": "vless://4d8c4a3b-eb7a-47ee-b0a6-18597bca5c11@144.31.131.15:443?flow=xtls-rprx-vision&type=tcp#TEST-remark",
		"vmess no remark":   "vmess://eyJ2IjoiMiIsImFkZCI6IjE3Mi4yMzYuMjUyLjE2MiIsInBvcnQiOiI0NDMiLCJpZCI6ImE3ZTI2NTQ1LTBmYjgtNGQ1MC05NGJjLTM3NDBkNTdhMzNlOCJ9=",
	}

	for name, line := range lines {
		t.Run(name, func(t *testing.T) {
			fp := FingerprintLine(line)
			if fp == "" {
				t.Errorf("FingerprintLine(%s) = empty, want non-empty (host:port must be extracted)", name)
			}
		})
	}

	// Две строки с одинаковым endpoint но разными remark -> одинаковый fp.
	a := FingerprintLine("ss://YWVyMTI4LWtleC1zdWJlMTQyQDEuMi4zLjQ6OTk5MA==#rem-A")
	b := FingerprintLine("ss://YWVyMTI4LWtleS1zdWJlMTQyQDEuMi4zLjQ6OTk5MA==#rem-B")
	if a != b {
		t.Errorf("same endpoint, different remark: fp differ (%q vs %q), want equal", a, b)
	}
}
