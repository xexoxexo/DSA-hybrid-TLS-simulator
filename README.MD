# PQC-TLS-Sim: Post-Quantum TLS 1.3 Handshake & Packet Fragmentation Simulator

<p align="center">
  <img src="https://raw.githubusercontent.com/xexoxexo/DSA-hybrid-TLS-simulator/main/src/assets/image.png" alt="image.png" width="180" />
</p>

[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![NIST PQC](https://img.shields.io/badge/NIST-PQC%20GO-1E3A8A?style=flat-square&logo=shield&logoColor=white)](https://nist.gov)


**PQC-TLS-Sim** is a high-performance, discrete-event network simulator written in Go that models the real-world infrastructure impact of migrating TLS 1.3 handshakes from classical cryptography (`X25519` + `ECDSA`) to hybrid (`X25519MLKEM768`) and pure Post-Quantum Cryptography (`ML-KEM-1024` + `ML-DSA-65`).

Built with **zero-allocation custom Data Structures and Algorithms (DSA)** and Go's native `crypto/mlkem` standard library, this tool quantifies how post-quantum key shares and certificate chains trigger TCP MTU fragmentation, router queue tail-drops, congestion window (`initcwnd`) stalls, and increased handshake latency—and evaluates how **RFC 8879 TLS Certificate Compression** mitigates these bottlenecks.

---

## System Architecture

```mermaid
flowchart TD
    subgraph CLI ["CLI Layer (cmd/sim/main.go)"]
        Flags["CLI Flags (-mtu, -rtt, -bw, -queue, -cwnd)"]
        Export["Data Exporter (-export-json, -export-csv)"]
    end

    subgraph Crypto ["Cryptographic Payload Generator (internal/crypto)"]
        Classic["Classic TLS 1.3\n(X25519 + ECDSA)"]
        Hybrid["Hybrid PQC\n(X25519MLKEM768 + ECDSA)"]
        Pure["Pure PQC\n(ML-KEM-1024 + ML-DSA-65)"]
        Compressed["Pure PQC + RFC 8879\n(Intermediate Suppression)"]
    end

    subgraph Engine ["Discrete-Event Network Engine (internal/network & internal/dsa)"]
        Frag["MTU Fragmentation & Sliding Window\n(TCP MSS & initcwnd Calculation)"]
        Ring["Circular Ring Buffer O(1)\n(Fixed-Capacity NIC/Router Queue)"]
        Heap["Min-Heap Priority Queue O(log N)\n(Event-Driven Packet Scheduler)"]
        Pool["sync.Pool Object Recycler\n(0 B/op Heap Allocation)"]
    end

    Flags --> Crypto
    Crypto --> Frag
    Frag -->|"Enqueue Packet"| Ring
    Ring -->|"Buffer Full -> Tail Drop (+1.5x RTT)"| Heap
    Ring -->|"Buffer Available"| Heap
    Pool <-->|"Get / Reset / Put"| Heap
    Heap -->|"SimResult Metrics"| CLI
    CLI --> Export
```

---

## Data Structures & Algorithms (DSA) Design

To accurately simulate high-concurrency network packet scheduling without Go Garbage Collector (GC) pauses, the simulator implements custom generic data structures in `internal/dsa`:

| Component | Data Structure / Pattern | Time Complexity | Space Complexity | Engineering Role |
| :--- | :--- | :--- | :--- | :--- |
| **Router NIC Queue** | Generic Circular `RingBuffer[T]` | **O(1)** Enqueue / Dequeue | **O(C)** fixed capacity | Models bounded router transmit buffers and deterministic *tail-drop* packet loss during bursty PQC handshakes. |
| **Event Scheduler** | Binary `Min-Heap` (`container/heap`) | **O(log N)** Push / Pop | **O(N)** active events | Orders out-of-order packet arrivals, transmission delays, and retransmission timeouts chronologically. |
| **Memory Recycler** | `sync.Pool` Object Pool | **O(1)** amortized | **O(1)** per worker | Eliminates heap allocations (`0 B/op`) for `NetworkEvent` structs across thousands of concurrent simulations. |
| **Packet Chunker** | Sliding Window & Ceiling Division | **O(P)** packets | **O(1)** | Splits `ClientHello` and `ServerHello` payloads into TCP MSS segments and applies `initcwnd` RTT penalties. |

---

## Memory & Performance Benchmarks

Benchmarks executed via `go test -v -bench=. -benchmem ./internal/dsa` demonstrate how the custom `RingBuffer[T]` and `sync.Pool`-backed `EventScheduler` outperform standard Go synchronization primitives in single-threaded discrete-event loops:

```text
BenchmarkRingBuffer-8                     341928401      3.48 ns/op      0 B/op     0 allocs/op
BenchmarkGoChannel-8                       42819412     28.14 ns/op      0 B/op     0 allocs/op
BenchmarkEventSchedulerWithPool-8          29841205     39.82 ns/op      0 B/op     0 allocs/op
BenchmarkConcurrentEventSchedulers-8       88412904     13.45 ns/op      0 B/op     0 allocs/op
```

### Key Takeaways from Benchmarks:
1. **~8x Faster Queueing (`3.48 ns/op` vs `28.14 ns/op`):** Unlike Go's built-in buffered `chan` (which acquires internal `hchan` mutex locks and interacts with the goroutine scheduler on every send/receive), `RingBuffer[T]` uses pure modular index arithmetic over a pre-allocated slice.
2. **Zero Heap Allocations (`0 B/op`):** Pairing `EventScheduler` with `sync.Pool` ensures `NetworkEvent` pointers are safely zeroed and recycled, preventing GC pressure during large-scale parameter sweeps.

---

## PQC Migration Findings & Simulation Results

Running the simulator under constrained mobile/edge network parameters (`-mtu=1460 -rtt=60 -bw=5 -queue=2 -cwnd=2`) exposes critical bottlenecks across four TLS 1.3 deployment profiles:

| Cryptographic Profile | Total Payload | MTU Packets | Packet Drops | Handshake Latency | Primary Bottleneck |
| :--- | :---: | :---: | :---: | :---: | :--- |
| **Classic TLS 1.3** (`X25519 + ECDSA`) | 1,834 B | 3 pkts | 0 pkts | 94.67 ms | None (fits within initial TCP window) |
| **Hybrid PQC** (`X25519MLKEM768 + ECDSA`) | 4,106 B | 3 pkts | 0 pkts | 94.98 ms | `ClientHello` approaches 1-MTU limit (1,436 B) |
| **Pure PQC** (`ML-KEM-1024 + ML-DSA-65`) | 17,837 B | 13 pkts | 9 pkts | 484.67 ms | `ServerHello` bursts 11 packets (2x `ML-DSA-65` certs) |
| **Pure PQC + RFC 8879 Compression** | 12,202 B | 10 pkts | 6 pkts | 334.67 ms | High-entropy keys/signatures resist Brotli/Zstd |

### Engineering Conclusions:
* **Why Hybrid PQC Works Today:** `X25519MLKEM768` keeps `ClientHello` just under the standard 1,460-byte TCP MSS threshold while retaining classical ECDSA certificates, achieving quantum-resistant key exchange with **near-zero latency overhead**.
* **The `ML-DSA-65` Certificate Chain Problem:** Moving to full post-quantum authentication inflates `ServerHello` by over **10x** (each `ML-DSA-65` certificate adds 1,952 B public key + 3,309 B signature). On networks with small router buffers (`-queue=2`) or conservative TCP `initcwnd`, this burst causes immediate tail-drops and multi-RTT stalls.
* **Impact of RFC 8879:** Because cryptographic keys and signatures have high entropy, Brotli/Zstd cannot compress them directly. However, **suppressing cached Intermediate CA certificates via RFC 8879** saves ~5.6 KB, cuts 3 full MTU packets, and reduces handshake latency by **~31%**.

---

## Quick Start & CLI Usage

### Prerequisites
* **Go 1.24 or higher** (required for standard library `crypto/mlkem` support)

### Installation & Execution
```bash
git clone https://github.com
cd pqc-tls-sim

# Run with default constrained mobile/edge profile
go run ./cmd/sim
```

### CLI Flags
```text
-mtu int
      Maximum TCP/MSS payload size in bytes (default 1460)
-rtt float
      Base network Round-Trip Time in milliseconds (default 60.0)
-bw float
      Link bandwidth in Mbps (default 5.0)
-queue int
      Router RingBuffer queue capacity in packets (default 2)
-cwnd int
      TCP Initial Congestion Window in packets (default 2)
-export-json string
      Output file path for structured JSON simulation report
-export-csv string
      Output file path for tabular CSV data (for plotting)
```

### Example Scenarios
```bash
# 1. Simulate high-latency cellular/VPN connection with small MTU (1350 B)
go run ./cmd/sim -mtu=1350 -rtt=120 -bw=2.5 -queue=2 -cwnd=2

# 2. Simulate modern data center / fiber network (RFC 6928 initcwnd=10)
go run ./cmd/sim -mtu=1460 -rtt=15 -bw=100 -queue=32 -cwnd=10

# 3. Export metrics to CSV and JSON for visualization
go run ./cmd/sim -rtt=80 -queue=4 -export-csv=results.csv -export-json=results.json
```

### Running Unit Tests & Benchmarks
```bash
go test -v -race -bench=. -benchmem ./internal/dsa
```

---

## Project Structure

```text
pqc-tls-sim/
├── cmd/
│   └── sim/
│       └── main.go              # CLI flags, tabwriter output, and JSON/CSV exporters
├── internal/
│   ├── crypto/
│   │   └── handshake.go         # NIST FIPS 203 (ML-KEM) & FIPS 204 (ML-DSA-65) payload builders
│   ├── dsa/
│   │   ├── dsa_test.go          # Unit tests, race checks, and B/op memory benchmarks
│   │   ├── minheap.go           # Binary Min-Heap event scheduler with sync.Pool recycling
│   │   └── ringbuffer.go        # Generic O(1) fixed-capacity circular buffer
│   └── network/
│       └── simulator.go         # Discrete-event MTU fragmentation & congestion window engine
├── go.mod
└── README.md
```

---

## References
* **NIST FIPS 203:** Module-Lattice-Based Key-Encapsulation Mechanism Standard (`ML-KEM`)
* **NIST FIPS 204:** Module-Lattice-Based Digital Signature Standard (`ML-DSA`)
* **RFC 8879:** TLS Certificate Compression
* **RFC 6928:** Increasing TCP's Initial Window (`initcwnd=10`)
