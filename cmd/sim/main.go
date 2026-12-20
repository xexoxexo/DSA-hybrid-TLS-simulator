package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"pqc-tls-sim/internal/crypto"
	"pqc-tls-sim/internal/network"
	"strconv"
	"text/tabwriter"
	"time"
)

// SimulationReport membungkus konfigurasi jaringan dan seluruh hasil skenario untuk ekspor JSON
type SimulationReport struct {
	Timestamp string              `json:"timestamp"`
	Config    network.SimConfig   `json:"network_config"`
	Results   []network.SimResult `json:"results"`
}

func main() {
	// 1. Definisi Flag CLI (Parameter Jaringan + Ekspor Data)
	mtu := flag.Int("mtu", 1460, "Ukuran maksimum payload TCP/MSS dalam byte (standar: 1460)")
	rtt := flag.Float64("rtt", 60.0, "Base Round-Trip Time (latensi jaringan) dalam milidetik")
	bw := flag.Float64("bw", 5.0, "Kecepatan bandwidth tautan dalam Mbps")
	queueCap := flag.Int("queue", 2, "Kapasitas RingBuffer antrean paket di router (dalam jumlah paket)")
	initCwnd := flag.Int("cwnd", 2, "TCP Initial Congestion Window (jumlah paket sebelum menunggu ACK)")

	exportJSONPath := flag.String("export-json", "", "Path file output JSON untuk menyimpan hasil simulasi (misal: report.json)")
	exportCSVPath := flag.String("export-csv", "", "Path file output CSV untuk diolah menjadi grafik (misal: report.csv)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "PQC-TLS-Sim: Simulator Fragmentasi & Latensi Handshake Post-Quantum\n\n")
		fmt.Fprintf(os.Stderr, "Penggunaan:\n  go run ./cmd/sim [opsi]\n\nOpsi yang tersedia:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nContoh Penggunaan Ekspor Grafik:\n")
		fmt.Fprintf(os.Stderr, "  go run ./cmd/sim -rtt=80 -queue=2 -export-csv=hasil_pqc.csv -export-json=hasil_pqc.json\n")
	}

	flag.Parse()

	// 2. Validasi input parameter jaringan
	if *mtu <= 0 || *bw <= 0 || *queueCap <= 0 || *initCwnd <= 0 || *rtt < 0 {
		log.Fatalf("Error: Semua parameter jaringan harus bernilai positif (rtt >= 0)")
	}

	// 3. Generate 4 profil kriptografi TLS 1.3
	classic, err := crypto.GenerateClassicX25519()
	if err != nil {
		log.Fatalf("Gagal membuat kunci X25519: %v", err)
	}

	hybridPQC, err := crypto.GenerateHybridX25519MLKEM768()
	if err != nil {
		log.Fatalf("Gagal membuat kunci X25519MLKEM768: %v", err)
	}

	purePQC, err := crypto.GeneratePurePQC()
	if err != nil {
		log.Fatalf("Gagal membuat kunci ML-KEM-1024: %v", err)
	}

	purePQCCompressed, err := crypto.GeneratePurePQCCompressed()
	if err != nil {
		log.Fatalf("Gagal membuat profil Pure PQC RFC 8879: %v", err)
	}

	// 4. menjalankan simulasi untuk setiap profil
	cfg := network.SimConfig{
		MTUPayloadBytes: *mtu,
		BaseRTTMs:       *rtt,
		BandwidthMbps:   *bw,
		RouterQueueCap:  *queueCap,
		InitCwndPackets: *initCwnd,
	}

	results := []network.SimResult{
		network.RunSimulation(classic, cfg),
		network.RunSimulation(hybridPQC, cfg),
		network.RunSimulation(purePQC, cfg),
		network.RunSimulation(purePQCCompressed, cfg),
	}

	// 5. mencetak ringkasan & tabel hasil di terminal
	fmt.Printf("=== KONFIGURASI SIMULASI JARINGAN ===\n")
	fmt.Printf("MTU Payload : %d B | Base RTT : %.1f ms | Bandwidth : %.1f Mbps\n", cfg.MTUPayloadBytes, cfg.BaseRTTMs, cfg.BandwidthMbps)
	fmt.Printf("Router Queue: %d pkts | InitCwnd : %d pkts\n\n", cfg.RouterQueueCap, cfg.InitCwndPackets)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ALGORITMA\tTOTAL BYTE\tJUMLAH PAKET\tPACKET DROP\tWAKTU HANDSHAKE")
	fmt.Fprintln(w, "---------\t----------\t------------\t-----------\t---------------")
	for _, r := range results {
		fmt.Fprintf(w, "%s\t%d B\t%d pkts\t%d pkts\t%.2f ms\n",
			r.ProfileName, r.TotalBytes, r.TotalPackets, r.DroppedPackets, r.TotalHandshakeMs)
	}
	w.Flush()

	// 6. mengekspor ke JSON jika flag -export-json diisi
	if *exportJSONPath != "" {
		if err := exportJSON(*exportJSONPath, cfg, results); err != nil {
			log.Fatalf("Gagal mengekspor JSON: %v", err)
		}
		fmt.Printf("\n[OK] Laporan JSON berhasil disimpan ke: %s\n", *exportJSONPath)
	}

	// 7. mengekspor ke CSV jika flag -export-csv diisi
	if *exportCSVPath != "" {
		if err := exportCSV(*exportCSVPath, cfg, results); err != nil {
			log.Fatalf("Gagal mengekspor CSV: %v", err)
		}
		fmt.Printf("[OK] Data CSV berhasil disimpan ke: %s\n", *exportCSVPath)
	}
}

func exportJSON(filepath string, cfg network.SimConfig, results []network.SimResult) error {
	report := SimulationReport{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Config:    cfg,
		Results:   results,
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath, data, 0644)
}

func exportCSV(filepath string, cfg network.SimConfig, results []network.SimResult) error {
	file, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Header CSV menyertakan parameter jaringan agar mudah digabung saat sweep testing
	header := []string{
		"Algorithm",
		"MTU_Bytes",
		"Base_RTT_Ms",
		"Bandwidth_Mbps",
		"Router_Queue_Cap",
		"Init_Cwnd_Pkts",
		"Total_Bytes",
		"Total_Packets",
		"Dropped_Packets",
		"Handshake_Time_Ms",
	}
	if err := writer.Write(header); err != nil {
		return err
	}

	for _, r := range results {
		row := []string{
			r.ProfileName,
			strconv.Itoa(cfg.MTUPayloadBytes),
			fmt.Sprintf("%.2f", cfg.BaseRTTMs),
			fmt.Sprintf("%.2f", cfg.BandwidthMbps),
			strconv.Itoa(cfg.RouterQueueCap),
			strconv.Itoa(cfg.InitCwndPackets),
			strconv.Itoa(r.TotalBytes),
			strconv.Itoa(r.TotalPackets),
			strconv.Itoa(r.DroppedPackets),
			fmt.Sprintf("%.2f", r.TotalHandshakeMs),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}
