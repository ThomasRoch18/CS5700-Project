# CS5700 Final Project - Simple Networked File-Storage Service

## Setup Instructions
### Install/Verify Dependencies
- `sudo apt update`
- `sudo apt install -y golang-go tcpdump iproute2 iputils-ping`
- `go mod download`
- `go version` (Developed on Go 1.27.4)
### Environment
- Project was developed on a Windows OS, testing/experiments were done on the WSL terminal, both client/server should be run in WSL terminals so that Linux commands like `sudo` can be run without errors, and because both are configured around the Linux loopback interface.
- go ```1.27.4``` was used for development, testing, and experimentation
- Uploaded files are stored in `storage/`
- Downloaded files are stored in `downloads/`
### Make Directories
- `mkdir -p testfiles captures`
- `dd if=/dev/urandom of=testfiles/benchmark.bin bs=1M count=1`
- Duplicate files must be deleted for successful upload

### Experimental Versions/Git
- `git clone https://github.com/ThomasRoch18/CS5700-Project`
- `cd CS5700-Project`
- `git fetch --tags`
#### Tags
- `pre-system-improvement`: Original implementation used for Experiments 1-4
    - `git switch --detach pre-system-improvement`
- `post-system-improvement`: Updated implementation supporting automatic reconnection and reauthentication
    - `git switch --detach post-system-improvement`

## Server Start Instructions
- In the root directory run:<br>
`wsl`<br>
`go run ./server`
- The server listens for TCP connections on Port 5000
- Keep the terminal running while using the application
- To terminate the server, press `Ctrl+C`

## Client Start Instructions
- In a new terminal, still in the root directory run:<br>
`wsl`<br>
`go run ./client`
- The client connects to the server at `127.0.0.1:5000`
- Authenticate by entering the following command in the client:<br>
`AUTH|user|password`
- The following commands can be used in the client to communicate with the server:<br>
    - `FILE|LIST`
    - `FILE|UPLOAD|testfiles/benchmark.bin`
    - `FILE|DOWNLOAD|benchmark.bin`
    - `FILE|DELETE|benchmark.bin`
    - `EXIT`

## Launching Multiple Clients Instructions
- To launch multiple clients, open multiple separate terminals and run:<br>
`go run ./client`
- Alternatively, multiple automated clients can be launched concurrently by running:<br>
`bash experiments/concurrency.sh x`
    - Replace `x` with number of clients you want to run

## Representative Operation
- The Representative Operation is uploading a 1 MiB file through an authenticated TCP connection
- Start the client:<br>
`go run ./client`
- Authenticate and upload the file:<br>
`AUTH|user|password`<br>
`FILE|UPLOAD|testfiles/benchmark.bin`
- File upload was selected because it represents one of the primary functions of the application, and involves both application-layer control messages and transmission of binary file data over TCP
- Response time is measured from immediately before the client sends the upload request until it receives the final upload acknowledgement from the server
- A successful upload is indicated by the server response ```ACK|UPLOAD```
- TCP connection establishment, authentication, and opening
  the local file are excluded from the response time measurement.

## TCP Message Framing
- Messages use delimiter-separated (using the | character) text messages with newline-based framing, with each message terminated by a newline character (`\n`)
- Messages involving file transfers include the filename and file size in bytes. This is necessary because TCP provides a continuous byte stream and does not preserve application message boundaries
- During an upload, the client waits for an `ACK|READY` response before transmitting the file
- Binary file transfers use length-based framing through
  `io.CopyN()`, which transfers exactly the specified number of bytes.
- The client automatically determines and includes the file size
  in the upload request sent to the server.

## Reproducing Experiments

### Experiment 1
- Ensure the server and client are both running within WSL.
- Remove any existing network impairments:
    - `sudo tc qdisc del dev lo root`
- Measure the baseline RTT:
    - `ping -c 20 127.0.0.1`
- Run 30 baseline upload operations:
    - `bash experiments/concurrency.sh 1 30`
- Introduce 100 ms of network latency:
    - `sudo tc qdisc replace dev lo root netem delay 100ms`
- Verify the network configuration:
    - `tc qdisc show dev lo`
    - `ping -c 20 127.0.0.1`
- Repeat the same 30 upload operations:
    - `bash experiments/concurrency.sh 1 30`
- Remove the induced latency:
    - `sudo tc qdisc del dev lo root`
#### Workload Parameters
- 1 client, 30 uploads per condition, 1 MiB per upload.
#### Metrics Collected
- Mean response time, successful operations,
  failed operations, and network RTT.

### Experiment 2
- Ensure no network impairments are currently active.
- Begin the baseline packet capture in a separate terminal:
    - `sudo tcpdump -i lo -nn -s 128 -w captures/loss_baseline.pcap 'tcp port 5000'`
- Run 100 baseline upload operations:
    - `bash experiments/concurrency.sh 1 100`
- Stop the packet capture using `Ctrl+C`.
- Introduce 5% packet loss:
    - `sudo tc qdisc replace dev lo root netem loss 5%`
- Verify the network configuration:
    - `tc -s qdisc show dev lo`
- Begin the second packet capture:
    - `sudo tcpdump -i lo -nn -s 128 -w captures/loss_5percent.pcap 'tcp port 5000'`
- Repeat the same 100 upload operations:
    - `bash experiments/concurrency.sh 1 100`
- Stop the packet capture using `Ctrl+C`.
- Remove the configured packet loss:
    - `sudo tc qdisc del dev lo root`
- Open both packet captures in Wireshark and apply the
  `tcp.analysis.retransmission` display filter.
#### Workload Parameters 
- 1 client, 100 uploads per condition, 1 MiB per upload.
#### Metrics Collected
- Mean response time, successful operations,
  failed operations, and TCP retransmissions.

### Experiment 3
- To reproduce Experiment 3, once setup is complete and with the server running, use the `concurrency.sh` script by running:<br>
`bash experiments/concurrency.sh x`
- And replace x with 1, 3, and 5 to simulate 1, 3, and 5 concurrent clients
    - `bash experiments/concurrency.sh 1 20`
    - `bash experiments/concurrency.sh 3 20`
    - `bash experiments/concurrency.sh 5 20`
- Results are printed in the terminal and also recorded in the `experiments/results` directory

#### Workload Parameters
- Concurrent clients: 1, 3, and 5
- Operations per client: 20
- Representative Operation: File upload
- File size: 1 MiB (1,048,576 bytes)
- Source file: `testfiles/benchmark.bin`
- Each client establishes one TCP connection and authenticates
  before performing its 20 upload operations.
- Each upload uses a unique filename to prevent filename conflicts

#### Metrics Collected
- Number of concurrent clients
- Total attempted operations
- Successful operations
- Failed operations
- Mean response time of successful operations (ms)

### Experiment 4
- Before repeating the experiment, ensure that the test files
  do not already exist in the server's storage directory,
  or use unique filenames for each run.
- This experiment must be run on the `pre-system-improvement` version
- Step 1: Generate test files
    - ```dd if=/dev/urandom of=testfiles/failure_before.bin bs=1M count=1```
    - ```dd if=/dev/urandom of=testfiles/failure_after.bin bs=1M count=1```
- Step 2: Start the server
    - `go run ./server`
- Step 3: Start a client in a separate terminal
    - `go run ./client`
- Step 4: Authenticate and perform a successful upload
    - `AUTH|user|password`
    - `FILE|UPLOAD|testfiles/failure_before.bin`
- Step 5: Terminate the server
    - Use `Ctrl+C`
- Step 6: Attempt another upload from the client
    - `FILE|UPLOAD|testfiles/failure_after.bin`
- Step 7: Observe client behavior, then restart server and if necessary, the client as well and authenticate the client
- Step 8: Perform another upload

## Scripts to Collect Measurements/Generate Graphs
- `experiments/concurrency.sh`
    - Automates workload generation, client execution,
      response time measurements, and operation success tracking.
    - Accepts two arguments: number of clients and operations
      per client (defaults to 20).
    - Experiment 1: `bash experiments/concurrency.sh 1 30`
    - Experiment 2: `bash experiments/concurrency.sh 1 100`
    - Experiment 3: `bash experiments/concurrency.sh x 20`
    - Results are stored in `experiments/results/`.

## Packet Captures
- `captures/loss_baseline.pcap`
    - Baseline network conditions.
    - 0 TCP retransmissions observed.
- `captures/loss_5percent.pcap`
    - Network conditions with 5% configured packet loss.
    - 131 TCP retransmissions observed.
- Packet captures were collected using tcpdump on the WSL
  loopback interface and analyzed using Wireshark.
- A snapshot length of 128 bytes was used to capture TCP
  header information while reducing the size of the capture files<br>
```sudo tcpdump -i lo -nn -s 128 -w captures/experiment.pcap 'tcp port 5000'```

- Perform the desired experiment while tcpdump is running.
- Press `Ctrl+C` to stop the packet capture.
- Captures can be read using the following command:

```tcpdump -nn -r captures/experiment.pcap```

- The generated `.pcap` files can also be opened in Wireshark
  for further TCP analysis

## Network Mystery
- Use the pre-system-improvement version.
- Ensure no artificial network impairments are active.
- Start the server in a Windows PowerShell terminal using go run ./server.
- Verify the WSL networking mode using wslinfo --networking-mode.
- From a WSL terminal, run bash experiments/concurrency.sh 1 30.
- Observe the number of successful operations and mean response time.
- Inspect client1.log in the corresponding experiments/results/ directory for connection errors.
- Terminate the Windows-hosted server using Ctrl+C.
- Start the server within WSL using go run ./server.
- Repeat bash experiments/concurrency.sh 1 30 and compare the results.

## System Improvement
- This must be run on the `post-system-improvement` version
- Start both the server and the client in `WSL2` terminals
- Authenticate the client
- Upload a file
- Use `Ctrl+C` on the server
- Restart the server
- Attempt another file upload without stopping the client
- Observe the automatic error detection, reconnection, and reauthentication