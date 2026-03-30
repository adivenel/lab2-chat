package client

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"simple-web-server/src/tracer"

	"github.com/gorilla/websocket"
)

const (
	socketBufferSize  = 1024
	messageBufferSize = 256
)

type AuthResponse struct {
	Token string `json:"token"`
	Name  string `json:"name"`
}

type Message struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Token   string `json:"token,omitempty"`
}

type Client struct {
	socket *websocket.Conn
	send   chan []byte
	room   *Room
	name   string
	token  string
}

var upgrader = &websocket.Upgrader{WriteBufferSize: socketBufferSize, ReadBufferSize: socketBufferSize}

func generateToken() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func (c *Client) Read() {
	for {
		var msg Message
		if err := c.socket.ReadJSON(&msg); err == nil {
			// Проверяем токен (опциональная проверка)
			if msg.Token != "" && msg.Token != c.token {
				c.socket.WriteMessage(websocket.TextMessage, []byte(`{"error":"invalid token"}`))
				break
			}

			msg.Name = c.name
			// Не отправляем токен другим клиентам
			msg.Token = ""
			data, _ := json.Marshal(msg)
			c.room.Forward <- data
		} else {
			break
		}
	}
	c.socket.Close()
}

func (c *Client) Write() {
	for msg := range c.send {
		if err := c.socket.WriteMessage(websocket.TextMessage, msg); err != nil {
			break
		}
	}
	c.socket.Close()
}

type Room struct {
	Forward chan []byte
	Join    chan *Client
	Leave   chan *Client
	Clients map[*Client]bool
	Tracer  tracer.Tracer
}

func NewRoom() *Room {
	return &Room{
		Forward: make(chan []byte),
		Join:    make(chan *Client),
		Leave:   make(chan *Client),
		Clients: make(map[*Client]bool),
	}
}

func (r *Room) Run() {
	for {
		select {
		case client := <-r.Join:
			r.Clients[client] = true
			r.Tracer.Trace("New client joined:", client.name, "token:", client.token)
		case client := <-r.Leave:
			delete(r.Clients, client)
			close(client.send)
			r.Tracer.Trace("Client left:", client.name, "token:", client.token)
		case msg := <-r.Forward:
			for client := range r.Clients {
				select {
				case client.send <- msg:
					r.Tracer.Trace(" -- sent to client:", client.name)
				default:
					delete(r.Clients, client)
					close(client.send)
					r.Tracer.Trace(" -- failed to send, cleaned up client:", client.name)
				}
			}
		}
	}
}

func (r *Room) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	name := req.URL.Query().Get("name")
	if name == "" {
		name = "Anonymous"
	}

	socket, err := upgrader.Upgrade(writer, req, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ServeHTTP: %v", err)
		return
	}

	// Генерируем уникальный токен для пользователя
	token := generateToken()

	client := Client{
		socket: socket,
		send:   make(chan []byte, messageBufferSize),
		room:   r,
		name:   name,
		token:  token,
	}

	// Отправляем токен клиенту сразу после подключения
	authResp := AuthResponse{
		Token: token,
		Name:  name,
	}
	authData, err := json.Marshal(authResp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to marshal auth response: %v", err)
		return
	}

	if err := socket.WriteMessage(websocket.TextMessage, authData); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to send auth token: %v", err)
		return
	}

	r.Join <- &client
	defer func() {
		r.Leave <- &client
	}()

	go client.Write()
	client.Read()
}
