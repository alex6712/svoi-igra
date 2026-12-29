// Команда svoi-igra запускает локальный сервер «Своей игры».
// Сервер, API, база SQLite и собранный фронтенд находятся в одном бинарнике:
// пользователь запускает его у себя и открывает игру в браузере.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"svoi-igra/internal/demo"
	"svoi-igra/internal/packimport"
	"svoi-igra/internal/server"
	"svoi-igra/internal/store"
	"svoi-igra/internal/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080",
		"адрес и порт сервера; 0.0.0.0:8080 открывает доступ из локальной сети")
	dbPath := flag.String("db", "svoi-igra.db", "файл базы данных SQLite")
	packsDir := flag.String("packs", "packs", "папка с JSON-пакетами вопросов")
	tokenFlag := flag.String("token", "", "токен ведущего (по умолчанию берётся из базы или генерируется)")
	openBrowser := flag.Bool("open", true, "открывать пульт ведущего в браузере при запуске")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	token, err := resolveToken(ctx, st, *tokenFlag)
	if err != nil {
		return err
	}

	// Папка пакетов необязательна: если её не удалось прочитать, игра всё равно
	// запустится с пакетами, которые уже есть в базе.
	syncPacks(ctx, st, *packsDir, logger)

	srv, err := server.New(server.Config{
		Store:    st,
		Token:    token,
		PacksDir: *packsDir,
		Assets:   web.Assets(),
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("занять адрес %s: %w", *addr, err)
	}
	baseURL := baseURL(listener.Addr())
	// Токен передаётся пульту во фрагменте адреса (#token=…): фрагмент не уходит
	// на сервер и не попадает в логи, а экранирование делает допустимым любой токен.
	hostURL := baseURL + "/host" + (&url.URL{Fragment: "token=" + token}).String()

	httpServer := &http.Server{
		Handler: srv.Handler(),
		// WriteTimeout не задаём: поток SSE должен оставаться открытым,
		// пока клиент сам его не закроет.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// Базовый контекст запросов — контекст сигнала остановки. Благодаря этому
		// при Ctrl+C обрываются и долгоживущие SSE-соединения, и Shutdown не ждёт их вечно.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	fmt.Printf("\n  Своя игра\n\n  Табло для телевизора:  %s/board\n  Пульт ведущего:        %s\n  Токен ведущего:        %s\n\n", baseURL, hostURL, token)
	if *openBrowser {
		openInBrowser(hostURL)
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- httpServer.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP-сервер: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("остановка сервера")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		// Например, если клиент так и не закрыл соединение — обрываем его силой.
		logger.Warn("корректно остановить сервер не удалось, закрываем соединения принудительно", "err", err)
		_ = httpServer.Close()
	}
	logger.Info("сервер остановлен")
	return nil
}

// resolveToken выбирает токен ведущего: приоритет у флага -token, затем
// сохранённого в базе значения, а если его нет — генерирует новый.
func resolveToken(ctx context.Context, st *store.Store, fromFlag string) (string, error) {
	stored, err := st.HostToken(ctx)
	if err != nil {
		return "", err
	}
	token := stored
	switch {
	case fromFlag != "":
		token = fromFlag
	case stored == "":
		token, err = generateToken()
		if err != nil {
			return "", err
		}
	}
	if token != stored {
		if err := st.SaveHostToken(ctx, token); err != nil {
			return "", err
		}
	}
	return token, nil
}

// generateToken возвращает случайный токен из 32 шестнадцатеричных символов.
func generateToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("сгенерировать токен: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// syncPacks создаёт папку пакетов (если её нет), при первом создании кладёт
// туда встроенные демо-пакеты и синхронизирует папку с базой.
// Ошибки не останавливают запуск: они пишутся в лог как предупреждения.
func syncPacks(ctx context.Context, st *store.Store, dir string, logger *slog.Logger) {
	_, statErr := os.Stat(dir)
	dirIsNew := errors.Is(statErr, os.ErrNotExist)

	if err := os.MkdirAll(dir, 0o755); err != nil {
		logger.Warn("не удалось создать папку пакетов", "папка", dir, "err", err)
		return
	}
	if dirIsNew {
		written, err := demo.WritePacks(dir)
		if err != nil {
			logger.Warn("не удалось записать демо-пакеты", "папка", dir, "err", err)
		} else if len(written) > 0 {
			logger.Info("в новую папку пакетов записаны демо-пакеты", "папка", dir, "файлы", written)
		}
	}

	result, err := packimport.SyncFolder(ctx, st, dir)
	if err != nil {
		logger.Warn("не удалось прочитать папку пакетов", "папка", dir, "err", err)
		return
	}
	logger.Info("папка пакетов синхронизирована",
		"папка", dir,
		"добавлено", result.Added,
		"обновлено", result.Updated,
		"удалено", result.Removed,
		"без_изменений", result.Unchanged,
	)
	for _, problem := range result.Problems {
		logger.Warn("пакет пропущен", "проблема", problem)
	}
}

// baseURL строит адрес, по которому пользователь откроет игру в браузере.
// Если сервер слушает все интерфейсы или петлевой адрес, используется localhost.
func baseURL(addr net.Addr) string {
	tcpAddr, ok := addr.(*net.TCPAddr)
	if !ok {
		return "http://" + addr.String()
	}
	host := "localhost"
	if !tcpAddr.IP.IsUnspecified() && !tcpAddr.IP.IsLoopback() {
		host = tcpAddr.IP.String()
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(tcpAddr.Port))
}

// openInBrowser запускает браузер с указанным адресом, не дожидаясь его закрытия.
// Если открыть не удалось (например, на сервере без графики), это не ошибка:
// адрес всё равно напечатан в консоли.
func openInBrowser(url string) {
	var command string
	var args []string
	switch runtime.GOOS {
	case "windows":
		command = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		command = "open"
		args = []string{url}
	default:
		command = "xdg-open"
		args = []string{url}
	}
	_ = exec.Command(command, args...).Start()
}
