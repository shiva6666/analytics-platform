package server

import "sync"

// Hub maintains the set of active WebSocket clients
// and broadcasts messages to them.
//
// Think of it like a group chat room —
// clients join, clients leave, messages get sent to everyone.
type Hub struct {
	// clients is a map of all connected browsers
	// map[*Client]bool means:
	//   key   = pointer to a Client (one per browser connection)
	//   value = bool (true = connected, we use map as a set)
	clients map[*Client]bool

	// broadcast is a channel — when you send a message here,
	// the hub forwards it to ALL connected clients
	// like shouting into the group chat
	broadcast chan []byte

	// register is a channel — when a new browser connects,
	// it sends itself here to join the hub
	register chan *Client

	// unregister is a channel — when a browser disconnects,
	// it sends itself here to leave the hub
	unregister chan *Client

	// mu protects the clients map from race conditions
	// (multiple goroutines might connect/disconnect at same time)
	mu sync.Mutex
}

// newHub creates a fresh Hub with all channels initialized
func newHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan []byte, 256), // buffered — holds 256 msgs before blocking
		register:   make(chan *Client),
		unregister: make(chan *Client),
	}
}

// Run starts the hub — it listens on all channels forever
// This runs in its own goroutine (we'll call "go hub.Run()")
func (h *Hub) Run() {
	for {
		// select is like a switch for channels —
		// it waits until ONE of these cases has data, then runs it
		select {

		// Case 1: a new browser just connected
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true // add to the map
			h.mu.Unlock()

		// Case 2: a browser just disconnected
		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client) // remove from map
				close(client.send)        // close their message channel
			}
			h.mu.Unlock()

		// Case 3: someone sent a broadcast message
		case message := <-h.broadcast:
			h.mu.Lock()
			// loop through ALL connected clients and send the message
			for client := range h.clients {
				select {
				case client.send <- message: // send to this client
				default:
					// if client's channel is full (they're too slow)
					// disconnect them to avoid blocking everyone else
					close(client.send)
					delete(h.clients, client)
				}
			}
			h.mu.Unlock()
		}
	}
}

// Count returns how many clients are currently connected
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}
