package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
)

type Client struct {
	name string
	conn net.Conn
}

type Server struct {
	password string
	clients  map[net.Conn]*Client
	mu       sync.Mutex
}

func NewServer(password string) *Server {
	return &Server{
		password: password,
		clients:  make(map[net.Conn]*Client),
	}
}

func (s *Server) addClient(c *Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[c.conn] = c
}

func (s *Server) removeClient(client *Client) {
	s.mu.Lock()
	delete(s.clients, client.conn)
	s.mu.Unlock()

	client.conn.Close()
	s.broadcastLine(fmt.Sprintf("* %s left the chat", client.name), client.conn)
}

func (s *Server) broadcastLine(line string, exclude net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	line = line + "\n"
	for _, c := range s.clients {
		if c.conn == exclude {
			continue
		}
		_, _ = c.conn.Write([]byte(line))
	}
}

func (s *Server) broadcast(from *Client, msg string) {
	line := fmt.Sprintf("Пользователь \"%s\": сказал %s", from.name, msg)
	s.broadcastLine(line, nil) // nil = рассылать всем, включая отправителя
}

func (s *Server) handleConnection(conn net.Conn) {
	var client *Client
	defer func() {
		if client != nil {
			s.removeClient(client)
		} else {
			conn.Close()
		}
	}()

	reader := bufio.NewReader(conn)

	// Первая строка должна быть PASS <pwd> <name>
	authLine, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	authLine = strings.TrimSpace(authLine)
	parts := strings.SplitN(authLine, " ", 3)
	if len(parts) < 3 || strings.ToUpper(parts[0]) != "PASS" {
		_, _ = conn.Write([]byte("Invalid auth format\n"))
		return
	}
	password := parts[1]
	name := strings.TrimSpace(parts[2])

	if password != s.password {
		_, _ = conn.Write([]byte("Wrong password\n"))
		return
	}

	client = &Client{name: name, conn: conn}
	s.addClient(client)
	_, _ = conn.Write([]byte("Joined chat\n"))
	s.broadcastLine(fmt.Sprintf("* %s joined the chat", client.name), conn)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err != io.EOF {
				fmt.Println("read error:", err)
			}
			return
		}
		msg := strings.TrimSpace(line)
		if msg == "" {
			continue
		}
		s.broadcast(client, msg)
	}
}

// getLocalIPs возвращает список адресов вида "ip:port" для всех локальных IPv4 интерфейсов (кроме loopback).
func getLocalIPs(port string) []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			default:
				continue
			}
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			ips = append(ips, net.JoinHostPort(ip.String(), port))
		}
	}
	return ips
}

// getOutboundIP возвращает локальный IP для исходящих соединений (работает на Android, когда getLocalIPs пустой).
func getOutboundIP(port string) string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer conn.Close()
	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || localAddr == nil {
		return ""
	}
	return net.JoinHostPort(localAddr.IP.String(), port)
}

func runServer(addr, password string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	server := NewServer(password)

	for {
		conn, err := ln.Accept()
		if err != nil {
			fmt.Println("accept error:", err)
			continue
		}
		go server.handleConnection(conn)
	}
}

func runClient(addr, password, name string) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Авторизация
	_, err = conn.Write([]byte(fmt.Sprintf("PASS %s %s\n", password, name)))
	if err != nil {
		return err
	}

	// Чтение из сервера
	go func() {
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if err != io.EOF {
					fmt.Println("connection error:", err)
				}
				os.Exit(0)
			}
			fmt.Print(line)
		}
	}()

	// Чтение из stdin и отправка на сервер
	stdinReader := bufio.NewReader(os.Stdin)
	for {
		text, err := stdinReader.ReadString('\n')
		if err != nil {
			return err
		}
		text = strings.TrimRight(text, "\r\n")
		if text == "" {
			continue
		}
		if text == "/quit" {
			fmt.Println("Exiting...")
			return nil
		}
		_, err = conn.Write([]byte(text + "\n"))
		if err != nil {
			return err
		}
	}
}

// readLineWithDefault читает строку из stdin; если пустая — возвращает defaultVal.
func readLineWithDefault(prompt, defaultVal string) string {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return defaultVal
	}
	line = strings.TrimSpace(strings.TrimSuffix(line, "\n"))
	if line == "" {
		return defaultVal
	}
	return line
}

func runInteractiveMenu() {
	fmt.Println("--- Wi-Fi Chat ---")
	fmt.Println("1. Создать хост")
	fmt.Println("2. Присоединиться к чату")
	choice := readLineWithDefault("Выберите (1 или 2): ", "")

	switch choice {
	case "1":
		password := readLineWithDefault("Пароль комнаты [123]: ", "123")
		portStr := readLineWithDefault("Порт [9000]: ", "9000")
		name := readLineWithDefault("Ваше имя [Host]: ", "Host")
		addr := net.JoinHostPort("0.0.0.0", portStr)
		go func() {
			_ = runServer(addr, password)
		}()
		fmt.Println("Чат-сервер запущен.")
		if ips := getLocalIPs(portStr); len(ips) > 0 {
			fmt.Println("Подключение:", strings.Join(ips, ", "))
		} else if out := getOutboundIP(portStr); out != "" {
			fmt.Println("Подключение:", out)
		} else {
			fmt.Println("Подключение: 127.0.0.1:" + portStr + " (только локально)")
		}
		fmt.Println("Вы в чате как", name+". Для выхода введите /quit.")
		if err := runClient("127.0.0.1:"+portStr, password, name); err != nil {
			fmt.Println("Ошибка:", err)
		}
	case "2":
		fmt.Print("Адрес хоста (IP:порт): ")
		reader := bufio.NewReader(os.Stdin)
		addrLine, _ := reader.ReadString('\n')
		addr := strings.TrimSpace(strings.TrimSuffix(addrLine, "\n"))
		if addr == "" {
			fmt.Println("Адрес не указан.")
			return
		}
		password := readLineWithDefault("Пароль [123]: ", "123")
		name := readLineWithDefault("Ваше имя: ", "user")
		if err := runClient(addr, password, name); err != nil {
			fmt.Println("Ошибка подключения:", err)
		}
	default:
		fmt.Println("Введите 1 или 2.")
	}
}

func main() {
	mode := flag.String("mode", "", "host | join (пусто = меню)")
	addr := flag.String("addr", "0.0.0.0:9000", "address for server or host to connect to")
	password := flag.String("password", "123", "chat room password")
	name := flag.String("name", "user", "nickname (for client)")
	flag.Parse()

	if *mode == "" {
		runInteractiveMenu()
		return
	}

	if *password == "" {
		*password = "123"
	}

	switch *mode {
	case "host":
		_, port, err := net.SplitHostPort(*addr)
		if err != nil {
			fmt.Println("Invalid address:", err)
			os.Exit(1)
		}
		go func() {
			_ = runServer(*addr, *password)
		}()
		fmt.Println("Chat server started.")
		if ips := getLocalIPs(port); len(ips) > 0 {
			fmt.Println("Connect at:", strings.Join(ips, ", "))
		} else if out := getOutboundIP(port); out != "" {
			fmt.Println("Connect at:", out)
		} else {
			fmt.Println("Connect at: 127.0.0.1:" + port + " (local only)")
		}
		fmt.Println("You are in the chat as", *name+". Type /quit to stop the server and exit.")
		if err := runClient("127.0.0.1:"+port, *password, *name); err != nil {
			fmt.Println("Client error:", err)
		}
	case "join":
		if err := runClient(*addr, *password, *name); err != nil {
			fmt.Println("Client error:", err)
		}
	default:
		fmt.Println("Unknown mode, use -mode=host or -mode=join")
	}
}
