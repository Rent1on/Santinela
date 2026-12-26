package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

type Stats struct {
	CPUPct     float64 `json:"cpu_pct"`
	MemUsedMB  float64 `json:"mem_used_mb"`
	MemLimitMB float64 `json:"mem_limit_mb"`
	RxMB       float64 `json:"rx_mb"`
	TxMB       float64 `json:"tx_mb"`
}

type cpuStats struct {
	Usage struct {
		Total uint64 `json:"total_usage"`
	} `json:"cpu_usage"`
	System uint64 `json:"system_cpu_usage"`
	Online uint64 `json:"online_cpus"`
}

// Stats: Docker сам делает два замера, поэтому ответ идёт секунду-две
func (c *Client) Stats(ctx context.Context, id string) (Stats, error) {
	var out Stats
	if !validContainerID.MatchString(id) {
		return out, errors.New("invalid container id")
	}
	url := fmt.Sprintf("http://localhost/containers/%s/stats?stream=false", id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return out, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("docker stats: %d", resp.StatusCode)
	}

	var raw struct {
		CPU    cpuStats `json:"cpu_stats"`
		PreCPU cpuStats `json:"precpu_stats"`
		Memory struct {
			Usage uint64            `json:"usage"`
			Limit uint64            `json:"limit"`
			Stats map[string]uint64 `json:"stats"`
		} `json:"memory_stats"`
		Networks map[string]struct {
			Rx uint64 `json:"rx_bytes"`
			Tx uint64 `json:"tx_bytes"`
		} `json:"networks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return out, err
	}

	const mb = 1024 * 1024
	cpu := float64(raw.CPU.Usage.Total) - float64(raw.PreCPU.Usage.Total)
	sys := float64(raw.CPU.System) - float64(raw.PreCPU.System)
	if cpu > 0 && sys > 0 {
		out.CPUPct = cpu / sys * float64(raw.CPU.Online) * 100
	}
	used := raw.Memory.Usage
	// файловый кэш не считаем, как и команда docker stats
	if cache := raw.Memory.Stats["inactive_file"]; cache < used {
		used -= cache
	}
	out.MemUsedMB = float64(used) / mb
	out.MemLimitMB = float64(raw.Memory.Limit) / mb
	for _, n := range raw.Networks {
		out.RxMB += float64(n.Rx) / mb
		out.TxMB += float64(n.Tx) / mb
	}
	return out, nil
}
