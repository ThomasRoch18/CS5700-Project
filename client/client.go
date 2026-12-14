package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const downloadsDir = "downloads"
const serverAddress = "127.0.0.1:5000"
const maxReconnectAttempts = 30
const reconnectDelay = 1 * time.Second
const connectionTimeout = 2 * time.Second

func main() {
	conn, err := net.Dial("tcp", serverAddress)

	if err != nil {
		log.Fatal(err)
	}

	defer func() {
		conn.Close()
	}()

	fmt.Println("Successfully connected to server")

	inputReader := bufio.NewReader(os.Stdin)
	serverReader := bufio.NewReader(conn)

	var authMessage string

	reconnect := func() bool {
		conn.Close()

		fmt.Println("Connection interrupted. Attempting recovery...")

		newConn, newReader, err := reconnectToServer(authMessage)

		if err != nil {
			log.Println("Unable to recover connection:", err)
			return false
		}

		conn = newConn
		serverReader = newReader

		fmt.Println("Connection restored. Please retry your operation.")

		return true
	}
	for {
		err := os.MkdirAll(downloadsDir, 0755)

		if err != nil {
			log.Fatal("Failed to create downloads directory:", err)
		}

		fmt.Print("Enter command: ")

		message, err := inputReader.ReadString('\n')

		if err != nil {
			log.Println(err)
			return
		}

		message = strings.TrimSpace(message)

		if message == "EXIT" {
			return
		}

		parts := strings.Split(message, "|")

		// Client side for UPLOAD 86-184
		if len(parts) == 3 &&
			parts[0] == "FILE" &&
			parts[1] == "UPLOAD" {

			file, err := os.Open(parts[2])

			if err != nil {
				log.Println("Failed to open file:", err)
				continue
			}

			info, err := file.Stat()

			if err != nil || !info.Mode().IsRegular() {
				file.Close()
				log.Println("Invalid local file")
				continue
			}

			filename := filepath.Base(parts[2])
			size := info.Size()

			// Timer for Experiment response time
			start := time.Now()

			_, err = fmt.Fprintf(
				conn,
				"FILE|UPLOAD|%s|%d\n",
				filename,
				size,
			)

			if err != nil {
				file.Close()
				log.Println("Failed to send upload request:", err)

				if !reconnect() {
					return
				}

				continue
			}

			response, err := serverReader.ReadString('\n')

			if err != nil {
				file.Close()
				log.Println("Failed to receive response:", err)

				if !reconnect() {
					return
				}

				continue
			}

			if strings.TrimSpace(response) != "ACK|READY" {
				file.Close()
				fmt.Println("Server response:", strings.TrimSpace(response))
				continue
			}

			bytesSent, err := io.CopyN(conn, file, size)

			file.Close()

			if err != nil {
				log.Println("Failed to transfer file:", err)
				if !reconnect() {
					return
				}

				continue
			}

			fmt.Printf("Sent %d bytes\n", bytesSent)

			response, err = serverReader.ReadString('\n')

			if err != nil {
				log.Println("Failed to receive upload confirmation:", err)
				if !reconnect() {
					return
				}

				continue
			}

			// End of timer for Experiment response time
			elapsed := time.Since(start)

			responseTime := float64(elapsed) / float64(time.Millisecond)

			if strings.TrimSpace(response) == "ACK|UPLOAD" {
				fmt.Printf("Response time: %.3f ms\n", responseTime)
			}

			fmt.Println("Server response:", strings.TrimSpace(response))

			continue
		}

		_, err = fmt.Fprintln(conn, message)

		if err != nil {
			log.Println("Failed to send message:", err)
			if !reconnect() {
				return
			}

			continue
		}

		response, err := serverReader.ReadString('\n')

		if err != nil {
			log.Println("Failed to receive response:", err)
			if !reconnect() {
				return
			}

			continue
		}

		responseParts := strings.Split(
			strings.TrimSpace(response), "|",
		)

		if len(parts) == 3 &&
			parts[0] == "AUTH" &&
			strings.TrimSpace(response) == "ACK|AUTH" {

			authMessage = message
		}

		// Client side for DOWNLOAD 220-287
		if responseParts[0] == "FILE_DATA" {
			if len(responseParts) != 3 {
				log.Println("Invalid download response")
				return
			}

			filename := responseParts[1]

			size, err := strconv.ParseInt(
				responseParts[2], 10, 64,
			)

			if err != nil || size < 0 {
				log.Println("Invalid download size")
				return
			}

			if !isFileNameValid(filename) {
				log.Println("Invalid download filename")
				return
			}

			filePath := filepath.Join(downloadsDir, filename)

			file, err := os.OpenFile(
				filePath,
				os.O_WRONLY|os.O_CREATE|os.O_EXCL,
				0644,
			)

			if err != nil {
				log.Println("Failed to create download file:", err)
				return
			}

			bytesReceived, err := io.CopyN(
				file,
				serverReader,
				size,
			)

			closeErr := file.Close()

			if err != nil {
				os.Remove(filePath)
				log.Println("Download transfer failed:", err)

				if !reconnect() {
					return
				}

				continue
			}

			if closeErr != nil {
				os.Remove(filePath)
				log.Println("Failed to close download file:", closeErr)
				continue
			}

			fmt.Printf(
				"Downloaded %s (%d bytes) successfully\n",
				filename,
				bytesReceived,
			)

			continue
		}

		fmt.Println("Server response:", strings.TrimSpace(response))
	}
}

func reconnectToServer(authMessage string) (
	net.Conn, *bufio.Reader, error,
) {
	var lastErr error

	for attempt := 1; attempt <= maxReconnectAttempts; attempt++ {
		fmt.Printf(
			"Reconnection attempt %d/%d\n",
			attempt,
			maxReconnectAttempts,
		)

		conn, err := net.DialTimeout(
			"tcp",
			serverAddress,
			connectionTimeout,
		)

		if err == nil {
			serverReader := bufio.NewReader(conn)

			err = restoreAuthentication(
				conn,
				serverReader,
				authMessage,
			)

			if err == nil {
				fmt.Println("Successfully reconnected to server")

				return conn, serverReader, nil
			}

			conn.Close()
		}

		lastErr = err
		log.Println("Reconnection failed:", err)

		if attempt < maxReconnectAttempts {
			time.Sleep(reconnectDelay)
		}
	}

	return nil, nil, fmt.Errorf(
		"maximum reconnection attempts reached: %w",
		lastErr,
	)
}

func restoreAuthentication(
	conn net.Conn,
	serverReader *bufio.Reader,
	authMessage string,
) error {
	if authMessage == "" {
		return nil
	}

	err := conn.SetDeadline(
		time.Now().Add(connectionTimeout),
	)

	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(conn, authMessage)

	if err != nil {
		return err
	}

	response, err := serverReader.ReadString('\n')

	if err != nil {
		return err
	}

	if strings.TrimSpace(response) != "ACK|AUTH" {
		return fmt.Errorf("reauthentication failed")
	}

	// Remove deadline for normal file operations
	err = conn.SetDeadline(time.Time{})

	if err != nil {
		return err
	}

	fmt.Println("Successfully reauthenticated")

	return nil
}

func isFileNameValid(filename string) bool {
	return filename != "" &&
		filename != "." &&
		filename != ".." &&
		filepath.Base(filename) == filename &&
		!strings.ContainsAny(filename, "/\\|:\r\n\x00")
}
