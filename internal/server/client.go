package server

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// how long to wait for a pong response (heartbeat check)
	pongWait = 60 * time.Second

	// how often to send a ping to check client is alive
	pingPeriod = (pongWait * 9) / 10

	// max size of a message from browser
	maxMessageSize = 512
)

// Client is one browser's WebSocket connection.
// Each connected browser = one Client instance.
type Client struct {
	// hub is the central hub this client belongs to
	hub *Hub

	// conn is the actual WebSocket connection to this browser
	conn *websocket.Conn

	// send is a buffered channel of messages waiting to go to this browser
	// hub writes here → writePump reads from here → sends to browser
	send chan []byte
}

// readPump reads messages FROM the browser
// Runs in its own goroutine per client
// Mostly we don't need browser→server messages for our live counter
// but we need this running to detect disconnections
func (c *Client) readPump() {
	defer func() {
		// when this function exits (browser disconnected)
		// unregister from hub and close connection
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)

	// set deadline — if no message received in pongWait seconds, disconnect
	c.conn.SetReadDeadline(time.Now().Add(pongWait))

	// when we get a pong back from browser, reset the deadline
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	// keep reading forever until connection drops
	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			// connection closed or error — stop the loop
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway,
				websocket.CloseAbnormalClosure,
			) {
				log.Printf("websocket error: %v", err)
			}
			break
		}
	}
}

// writePump sends messages TO the browser
// Runs in its own goroutine per client
// Reads from c.send channel and forwards to browser
func (c *Client) writePump() {
	// ticker fires every pingPeriod to send a heartbeat ping
	ticker := time.NewTicker(pingPeriod)

	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		// Case 1: a message is waiting in our send channel
		case message, ok := <-c.send:
			// set a write deadline — if browser is too slow, disconnect
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))

			if !ok {
				// hub closed our channel — send close message to browser
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			// send the message to the browser as a text message
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

		// Case 2: time to send a ping (heartbeat)
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return // browser didn't respond, disconnect
			}
		}
	}
}
