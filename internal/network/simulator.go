package network

import (
	"math"
	"pqc-tls-sim/internal/crypto"
	"pqc-tls-sim/internal/dsa"
)

type SimConfig struct {
	MTUPayloadBytes int     `json:"mtu_payload_bytes"`
	BaseRTTMs       float64 `json:"base_rtt_ms"`
	BandwidthMbps   float64 `json:"bandwidth_mbps"`
	RouterQueueCap  int     `json:"router_queue_cap"`
	InitCwndPackets int     `json:"init_cwnd_packets"`
}

type SimResult struct {
	ProfileName      string  `json:"profile_name"`
	TotalBytes       int     `json:"total_bytes"`
	TotalPackets     int     `json:"total_packets"`
	DroppedPackets   int     `json:"dropped_packets"`
	TotalHandshakeMs float64 `json:"total_handshake_ms"`
}

func RunSimulation(profile crypto.HandshakeProfile, cfg SimConfig) SimResult {
	scheduler := dsa.NewEventScheduler()
	routerBuf := dsa.NewRingBuffer[int](cfg.RouterQueueCap)

	clientPkts := int(math.Ceil(float64(profile.ClientHelloBytes) / float64(cfg.MTUPayloadBytes)))
	serverPkts := int(math.Ceil(float64(profile.ServerHelloBytes) / float64(cfg.MTUPayloadBytes)))

	currentTime := 0.0
	dropped := 0

	// 1. Fase ClientHello
	for i := 0; i < clientPkts; i++ {
		txDelay := (float64(cfg.MTUPayloadBytes) * 8.0) / (cfg.BandwidthMbps * 1000.0)
		cwndPenalty := float64(i/cfg.InitCwndPackets) * cfg.BaseRTTMs
		isRetransmit := false

		if err := routerBuf.Enqueue(i); err != nil {
			dropped++
			isRetransmit = true
			cwndPenalty += cfg.BaseRTTMs * 1.5
		}

		arrival := currentTime + (cfg.BaseRTTMs / 2.0) + txDelay + cwndPenalty
		scheduler.ScheduleEvent(i+1, "Client", cfg.MTUPayloadBytes, arrival, isRetransmit)
	}

	var lastClientArrival float64
	for scheduler.HasEvents() {
		ev := scheduler.NextEvent()
		_, _ = routerBuf.Dequeue()
		if ev.ArrivalTimeMs > lastClientArrival {
			lastClientArrival = ev.ArrivalTimeMs
		}
		scheduler.ReleaseEvent(ev)
	}

	// 2. Fase ServerHello
	for i := 0; i < serverPkts; i++ {
		txDelay := (float64(cfg.MTUPayloadBytes) * 8.0) / (cfg.BandwidthMbps * 1000.0)
		cwndPenalty := float64(i/cfg.InitCwndPackets) * cfg.BaseRTTMs
		isRetransmit := false

		if err := routerBuf.Enqueue(i + 100); err != nil {
			dropped++
			isRetransmit = true
			cwndPenalty += cfg.BaseRTTMs * 1.5
		}

		arrival := lastClientArrival + (cfg.BaseRTTMs / 2.0) + txDelay + cwndPenalty
		scheduler.ScheduleEvent(i+101, "Server", cfg.MTUPayloadBytes, arrival, isRetransmit)
	}

	var totalTime float64
	for scheduler.HasEvents() {
		ev := scheduler.NextEvent()
		_, _ = routerBuf.Dequeue()
		if ev.ArrivalTimeMs > totalTime {
			totalTime = ev.ArrivalTimeMs
		}
		scheduler.ReleaseEvent(ev)
	}

	return SimResult{
		ProfileName:      profile.Name,
		TotalBytes:       profile.ClientHelloBytes + profile.ServerHelloBytes,
		TotalPackets:     clientPkts + serverPkts,
		DroppedPackets:   dropped,
		TotalHandshakeMs: totalTime,
	}
}
