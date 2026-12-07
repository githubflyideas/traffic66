# Capacity and accuracy measurements

Every figure on this page comes from a test in this repository. Run the commands
below on your own hardware and compare. The numbers were measured once, on the
machine described here; they are a reference point, not a guarantee.

## The machine

| | |
|---|---|
| CPU | Intel Xeon @ 2.30 GHz, 4 cores (a cloud virtual machine) |
| Memory | 16 GB |
| Go | 1.27.4 |
| Storage | the virtual machine's disk (no particular tuning) |
| Settings | the defaults: database cache 10% of memory, `-sampling-wait 5m` |

## Accuracy

The tests in `internal/accuracy` generate traffic whose byte count is known,
send it through the collector, the pipeline and the store, and compare what
the store holds with what was generated.

```
go test ./internal/accuracy/ -v -run 'SFlowSampled|NetFlow9Sampled|IPFIXLate|GroundTruth'
```

| Case | Result |
|---|---|
| sFlow without sampling: untagged, 802.1Q, QinQ, two MPLS labels, with and without a VLAN in the switch record | exact, to the byte (IP bytes and link-layer bytes both) |
| NetFlow v5 without sampling | exact, to the byte |
| sFlow 1:1000 sampling, 3% of the datagrams lost on the way | stored 47.343 GB for 47.457 GB sent, error −0.24% |
| NetFlow v9 1:100 sampling, 5% of the export packets lost | stored 194.572 GB for 194.504 GB sent, error +0.03% |
| IPFIX whose sampling rate arrives two minutes after the data | exact: the records held in the meantime are scaled, not counted 1:1 |
| The same flow reported by two devices | counted once |

Sampling is statistical: the total is accurate, and the smaller the traffic of
one host or one hour is, the fewer samples it rests on and the larger its
sampling error. Check a figure that matters against the interface counters
(the Interface check page does this).

## Intake under load

`TestLoadUDP` sends IPFIX over real UDP sockets at a chosen rate for 30 seconds
into the whole receive path (listener, decoder, pipeline, store) and counts
what arrives.

```
T66_LOAD=1 T66_LOAD_RATE=5000 T66_LOAD_SECS=30 go test ./internal/accuracy/ -run 'TestLoadUDP$' -v
```

| Records per second (sent) | Records sent | Records the pipeline saw | Dropped | CPU (one core = 100%) | Memory (resident) |
|---|---|---|---|---|---|
| 1,800 | 59,400 | 59,400 | 0 | 6% | 118 MB |
| 4,500 | 149,400 | 149,400 | 0 | 12% | 179 MB |
| 9,100 | 299,700 | 299,700 | 0 | 20% | 257 MB |
| 18,000 | 599,400 | 599,400 | 0 | 38% | 428 MB |
| 30,000 | 1,199,700 | 1,199,700 | 0 | 58% | 724 MB |

The CPU figure includes the test's own sender. Nothing was dropped at any rate;
30,000 records per second is where the sender on this machine stopped being
able to go faster, so the limit of the receive path is higher than that.
Records are lost in practice before they reach the program: the receive buffer
of the operating system (raise `net.core.rmem_max`, see the manual) and the
network.

## Queries over stored data

`TestLoadQueries` loads data at the design rate (5,000 records per second) and
times the queries the pages make.

```
T66_LOAD=1 T66_LOAD_HOURS=1 go test ./internal/accuracy/ -run 'TestLoadQueries$' -v -timeout 20m
```

One hour: 18,000,000 records (22,351,772 stored rows).

| Query | Time |
|---|---|
| 24 hours, totals (from the summaries) | 26 ms |
| 24 hours, series by application (summaries) | 100 ms |
| 24 hours, top 66 clients (summaries) | 37 ms |
| 24 hours, top 66 ports (summaries) | 7 ms |
| 1 hour, totals (from the flow records) | 1.2 s |
| 1 hour, series by application (flow records) | 0.6 s |
| 1 hour, one host, totals (flow records) | 1.1 s |
| 1 hour, top 66 conversations (flow records) | 3.6 s |
| Latest 200 flow records | 0.8 s |

The 24-hour queries above are answered from the hourly summaries, which is why
they take milliseconds whatever the volume. A query that narrows to one host or
one conversation reads the flow records.

## Sizing

The disk figure comes from the same test: 1.83 GB for the hour above, about
102 bytes per record with the summaries included. The test's traffic is
generated, so real traffic compresses differently; measure on yours.

| Records per second | Per day | Flow detail for 7 days |
|---|---|---|
| 500 | 4.4 GB | 31 GB |
| 1,000 | 8.8 GB | 61 GB |
| 2,000 | 17.6 GB | 123 GB |
| 5,000 | 43.9 GB | 307 GB |

The summaries (180 days) add little to this. `-retention-days` sets how many
days of flow detail are kept; `-min-free` keeps free space on the disk by
removing the oldest flow files early when the disk runs low (the summaries
stay). Memory is in the intake table above, measured at each rate; the query
test, which also holds 22 million rows loaded in one process, peaked at 2.5 GB.

The records per second your devices send is on the Sources page, per device.
