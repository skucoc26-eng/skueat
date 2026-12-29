package main

import (
	_ "embed"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"restaurant-api/internal/config"
	"restaurant-api/internal/handler"
	"restaurant-api/internal/repository"
	"restaurant-api/internal/service"
)

//go:embed restaurants.json
var bundledCatalog []byte

func main() {
	// 1. 환경 설정 로드
	cfg := config.LoadConfig()

	// 2. 로깅 시스템 초기화
	setupLogger()

	// 3. 데이터베이스 초기화
	db, err := repository.InitDB(cfg.DatabasePath, bundledCatalog)
	if err != nil {
		log.Fatalf("FATAL 데이터베이스 초기화 실패: %v", err)
	}
	log.Println("INFO  데이터베이스 연결 및 초기화 완료")

	// 4. 의존성 주입 (Repository -> Service -> Handler)
	restRepo := repository.NewRestaurantRepository(db)
	revRepo := repository.NewReviewRepository(db)

	restSvc := service.NewRestaurantService(restRepo)
	revSvc := service.NewReviewService(db, restRepo, revRepo)
	authSvc := service.NewAuthService(cfg)

	pageHandler := handler.NewPageHandler(cfg)
	restHandler := handler.NewRestaurantHandler(restSvc)
	revHandler := handler.NewReviewHandler(revSvc)
	authHandler := handler.NewAuthHandler(authSvc, db)

	appHandler := handler.NewHandler(cfg, pageHandler, restHandler, revHandler, authHandler)
	appHandler.Admin = handler.NewAdminHandler(cfg, db)
	appHandler.Account = handler.NewAccountHandler(cfg, service.NewAccountService(db, cfg.SessionSecret))

	// 5. Gin 엔진 생성 및 미들웨어/라우터 구성
	r := newRouter()

	appHandler.SetupRouter(r)

	// 6. 서버 실행
	log.Printf("INFO  서버가 %s 에서 리스닝 중입니다.\n", cfg.Addr())
	server := &http.Server{
		Addr: cfg.Addr(), Handler: r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("FATAL 서버 실행 실패: %v", err)
	}
}

func newRouter() *gin.Engine {
	r := gin.New()
	// 패닉 시 요청 헤더와 쿼리를 덤프하지 않고 접근 로그에 상태 코드만 남깁니다.
	r.Use(customLoggerMiddleware(), gin.RecoveryWithWriter(nil))
	return r
}

// setupLogger 로그 디렉토리 및 파일/표준출력 멀티라이터 설정
func setupLogger() {
	if err := os.MkdirAll("logs", 0o750); err != nil {
		log.Printf("로그 디렉터리를 만들 수 없습니다: %v", err)
		return
	}

	f, err := os.OpenFile("logs/app.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		log.Printf("로그 파일을 열 수 없습니다: %v", err)
		return
	}

	multiWriter := io.MultiWriter(f, os.Stdout)
	gin.DefaultWriter = multiWriter
	log.SetOutput(multiWriter)
	log.SetFlags(0)
}

// customLoggerMiddleware Gin 커스텀 로그 포맷터
func customLoggerMiddleware() gin.HandlerFunc {
	return gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		level := "INFO "
		if param.StatusCode >= 400 && param.StatusCode < 500 {
			level = "WARN "
		} else if param.StatusCode >= 500 {
			level = "ERROR"
		}

		return fmt.Sprintf("%s [%d] %s %s (%s)\n",
			level,
			param.StatusCode,
			param.Method,
			param.Request.URL.EscapedPath(),
			param.Latency,
		)
	})
}
