<div align="center">
  <img src="cmd/static/logo.svg" width="72" height="72" alt="">
  <h1>skueat · 스쿠잇</h1>
  <p>성결대학교 주변 식당과 카페를 찾는 지도 서비스</p>
  <p><strong><a href="https://skueat.fly.dev/">스쿠잇 바로가기 ↗</a></strong></p>
</div>

## 주요 기능

- **지도와 검색** · 식당 이름, 주소, 음식 종류, 메뉴로 검색하고 지도와 목록에서 결과를 함께 봅니다. 모바일에서는 하단 목록을 끌어올려 식당을 비교할 수 있습니다.
- **룰렛 추천** · 현재 검색 결과에서 한 곳을 뽑습니다. 식사할 곳만 찾을 때는 카페·디저트와 술집을 각각 제외할 수 있습니다.
- **길찾기** · 내 위치를 확인하고 카카오맵, 카카오내비, 네이버 지도 중 설정한 앱으로 길찾기를 엽니다.
- **별점과 한 줄 평** · 카카오로 로그인하면 식당마다 한 번씩 1~5점을 매길 수 있습니다. 작성자 이름은 일부 가리기, 익명, 닉네임, 계정 이름 중에서 선택합니다.
- **화면 설정** · 밝은 테마와 어두운 테마를 전환하고 지도 마커를 켜거나 끌 수 있습니다.

## 기술 구성

| 영역 | 사용 기술 |
| --- | --- |
| 화면 | HTML, CSS, JavaScript, 카카오맵 JavaScript API |
| 서버 | Go 1.26.12, Gin 1.13, 카카오 OAuth 2.0, gin-contrib/sessions |
| 데이터 | SQLite, GORM, glebarez/sqlite |
| 배포 | Docker, GitHub Actions, Fly.io |

[서버 진입점](cmd/main.go)에서 데이터베이스를 초기화하고 [라우터](internal/handler/handler.go)를 구성합니다. [핸들러](internal/handler)는 HTTP 요청을 처리하고, [서비스](internal/service)는 리뷰 등록과 권한 관리 같은 규칙을 적용합니다. 식당과 리뷰의 조회·저장은 [저장소 계층](internal/repository)에서 담당합니다.

[화면 진입점](cmd/static/app.js)은 브라우저의 ES 모듈을 사용합니다. 별도 빌드 없이 [식당 목록과 검색](cmd/static/restaurants.js), [지도와 위치](cmd/static/map.js), [한 줄 평](cmd/static/reviews.js), [룰렛](cmd/static/roulette.js), [모바일 목록](cmd/static/sheet.js), [테마와 설정](cmd/static/settings.js)을 불러옵니다.

[이메일 계정 핸들러](internal/handler/account_handler.go)는 요청 검증과 호출 제한, 쿠키 처리를 담당합니다. [계정 서비스](internal/service/account_service.go)는 인증 코드 발급과 확인, 가입, 비밀번호 검증과 서버 세션 저장을 처리합니다.

### 검색과 데이터 관리

- **식당 목록 수정** · `cmd/restaurants.json` 한 곳에서 관리합니다. 빌드할 때 같은 파일을 실행 파일에 포함합니다. 시작할 때 외부 파일을 읽지 못하거나 비어 있거나 장소 ID가 잘못된 경우, 빈 DB에는 빌드에 포함된 목록을 넣고 식당이 있는 DB는 그대로 유지합니다.

- **여러 분류로 찾기** · [식당 데이터](cmd/restaurants.json)에는 대표 분류(`food`)와 추가 태그(`tags`)가 있습니다. 예를 들어 쿠니라멘 1호점은 대표 분류가 일식이고 면요리 태그도 있어 두 필터에서 모두 찾을 수 있습니다. [검색 코드](internal/repository/restaurant_repo.go)
- **식당 정보가 바뀌어도 별점 유지** · 서버를 시작할 때 카카오 장소 ID로 기존 식당을 찾아 상호, 주소, 분류, 좌표를 갱신합니다. 내부 식당 ID를 유지해 리뷰와 평점이 이어집니다. JSON에서 빠진 식당도 자동으로 삭제하지 않습니다. [동기화 코드](internal/repository/db.go) · [별점 보존 테스트](internal/repository/db_test.go)
- **SQLite 동시 쓰기 처리** · 데이터베이스 연결을 하나로 제한해 쓰기 작업을 순서대로 처리합니다. [동시 쓰기 테스트](internal/service/management_service_test.go)에서는 고루틴 12개가 동시에 보낸 이용 기록이 모두 저장되는지 확인합니다.

## 로컬 실행

Go 1.26.12 이상이 필요합니다. 프런트엔드 테스트에는 Node.js 22를 사용합니다.

1. [Kakao Developers](https://developers.kakao.com/)에서 앱을 만들고 카카오맵과 카카오 로그인을 활성화합니다.
2. 웹 사이트 도메인에 `http://localhost:8080`, 카카오 로그인 Redirect URI에 `http://localhost:8080/auth/kakao/callback`을 등록합니다.
3. `cmd/.env`를 만들고 아래 두 키를 발급받은 값으로 교체합니다.

```dotenv
KAKAO_API_KEY=your_kakao_javascript_key
REST_API_KEY=your_kakao_rest_api_key
APP_DOMAIN=http://localhost:8080
```

프로젝트 루트에서 다음 명령을 실행한 뒤 [로컬 서비스](http://localhost:8080)를 엽니다.

```sh
go mod download
cd cmd
go run .
```

기본값은 `APP_HOST=0.0.0.0`, `APP_PORT=8080`, `DATABASE_PATH=restaurants.db`입니다. 위 명령으로 실행하면 `cmd/restaurants.db`가 생성됩니다. `SESSION_SECRET`을 생략하면 재시작할 때마다 임시 키가 바뀌어 기존 로그인 세션이 만료됩니다. `.env`와 인증 정보는 Git에 커밋하지 마세요.

<details>
<summary>Docker로 로컬 실행하기</summary>

프로젝트 루트에서 실행합니다. 컨테이너를 다시 만들어도 데이터가 남도록 SQLite 파일을 별도 볼륨에 저장합니다.

```sh
docker build -t skueat .
docker run --rm -p 8080:8080 --env-file cmd/.env -e DATABASE_PATH=/app/data/restaurants.db -v skueat_data:/app/data skueat
```

</details>

<details>
<summary>이메일 회원가입과 로그인 설정 및 테스트</summary>

메인 화면의 **이메일 로그인** 또는 `/account`에서 시작합니다. 신규 가입 인증 메일은 스쿠잇 발신 계정의 Gmail API로 보냅니다. 가입자는 Google 계정이 필요 없습니다. 발송 설정이 없어도 카카오 로그인과 기존 이메일 계정 로그인은 가능합니다. 같은 사람이 카카오와 이메일로 각각 가입하면 별도 계정으로 관리합니다.

- 이름, 이메일, 비밀번호, 생년월일은 필수이며 학과와 학번은 선택입니다. 이름은 앞뒤 공백을 제거한 뒤 1~15자입니다.
- 비밀번호는 8자 이상, 72바이트 이내입니다. 영문 대문자와 소문자를 모두 사용하기, 숫자 포함하기, 특수문자(`!@#$%^&*`) 포함하기 중 두 조건 이상을 충족해야 합니다.
- 이메일은 앞뒤 공백을 없애고 소문자로 바꿔 중복을 확인합니다. 8자리 코드는 10분간 유효하며 5회 틀리면 새 코드가 필요합니다. 60초 뒤 재발송할 수 있고 가장 최근에 발송된 코드만 유효합니다.

### Gmail API 발신 계정 설정

1. [Google Cloud에서 Gmail API](https://console.cloud.google.com/apis/library/gmail.googleapis.com)를 사용 설정합니다. Google Auth Platform에서 앱 이름과 지원 이메일을 등록하고 [발송 권한](https://developers.google.com/workspace/gmail/api/auth/scopes) `https://www.googleapis.com/auth/gmail.send`만 추가합니다. 외부 앱 테스트 중에는 메일을 보낼 계정을 테스트 사용자로 등록합니다.
2. [클라이언트](https://console.cloud.google.com/auth/clients)에서 **웹 애플리케이션**을 만들고 승인된 리디렉션 URI에 `https://developers.google.com/oauthplayground`를 등록합니다. 사이트 주소와 카카오 콜백 주소는 그대로 둡니다.
3. [Google OAuth 2.0 Playground](https://developers.google.com/oauthplayground/) 설정에서 **Use your own OAuth credentials**를 선택하고 위 클라이언트 ID와 보안 비밀번호를 입력합니다. **Offline**과 **Consent Screen**을 선택합니다.
4. Step 1에 위 권한 주소를 입력하고 **Authorize APIs**에서 발신 계정으로 동의합니다. Step 2에서 **Exchange authorization code for tokens**를 누르고 **Refresh token**을 보관합니다. 액세스 토큰은 서버가 자동으로 갱신합니다.
5. 아래 네 값을 로컬에서는 `cmd/.env`에, 운영에서는 `skueat` 앱의 Fly.io Secrets에 각각 설정합니다. 발신 주소에는 동의한 Gmail 주소만 입력합니다. 비밀값을 소스 코드, 채팅, 로그에 남기지 마세요.

```dotenv
GMAIL_SENDER=your-sender@gmail.com
GMAIL_CLIENT_ID=your-client-id.apps.googleusercontent.com
GMAIL_CLIENT_SECRET=your-client-secret
GMAIL_REFRESH_TOKEN=your-refresh-token
```

외부 앱이 **Testing** 상태이면 이 권한으로 발급한 [갱신 토큰은 7일 후 만료됩니다](https://developers.google.com/identity/protocols/oauth2#expiration). 상시 운영 시 Google의 게시 및 검증 요건을 확인하고 운영 상태에서 다시 동의해 발급받은 토큰을 설정하세요.

### 내 메일함으로 테스트하기

서버를 재시작하고 `/account#signup-heading`에서 본인이 확인할 수 있는 미가입 주소로 인증 코드를 요청합니다. 받은 8자리 코드로 가입한 뒤 이메일과 비밀번호로 로그인합니다. 인증 코드 요청에서 503이 나오면 설정 누락 여부를, 502가 나오면 Gmail API 활성화, 발신 계정의 동의와 갱신 토큰 유효 여부를 먼저 확인합니다.

</details>

## 테스트

프로젝트 루트에서 실행합니다. GitHub Actions도 같은 명령으로 서버와 브라우저 스크립트를 검사합니다.

```sh
go test ./...
node --test cmd/static/*.test.cjs
```

## 배포와 운영

[skueat.fly.dev](https://skueat.fly.dev/)는 Fly.io에서 운영합니다. `main` 또는 `master`에 푸시하면 [GitHub Actions](.github/workflows/fly-deploy.yml)가 테스트를 실행하고, 통과하면 [Docker 이미지](Dockerfile)를 빌드해 배포합니다. [Fly.io 설정](fly.toml)은 `skueat_data` 볼륨을 `/app/data`에 연결해 SQLite 파일을 보존합니다.

<details>
<summary>배포 설정과 수동 배포</summary>

- GitHub 저장소의 Actions Secrets에 `FLY_API_TOKEN`을 등록합니다.
- Fly.io 앱에 `APP_DOMAIN=https://skueat.fly.dev`를 설정하고 `KAKAO_API_KEY`, `REST_API_KEY`, 고정된 난수 `SESSION_SECRET`을 Secrets로 등록합니다. 카카오 앱에도 운영 도메인과 콜백 주소를 등록합니다.
- 수동 배포가 필요할 때는 프로젝트 루트에서 `flyctl deploy`를 실행합니다. 이 명령은 현재 작업 폴더의 코드를 운영 앱에 배포합니다.

</details>

<details>
<summary>운영자 권한과 최고 관리자 설정</summary>

운영자는 로그인 후 **설정 → 운영자 관리**에서 리뷰와 이용 통계를 관리합니다. 최고 관리자는 `/admin/login`에서 비밀번호와 인증 앱 코드로 로그인하며 회원 검색, 운영 권한 부여·회수, 권한 변경 이력 조회도 할 수 있습니다. 권한은 요청마다 검사합니다. 권한을 회수하면 기존 관리 세션은 폐기됩니다.

**최고 관리자 계정 준비**

아래 PowerShell 명령은 프로젝트 루트에서 실행합니다. 생성 파일에는 평문 비밀번호가 있으므로 저장소 밖에 보관하고 공유하지 마세요.

```powershell
go run ./cmd/admin-password -output "$env:LOCALAPPDATA\skueat-admin\admin-credentials.json"
```

인증 앱에 160비트 이상 난수로 만든 TOTP 키를 등록합니다. 키는 패딩 없는 Base32 형식이며 SHA-1, 6자리, 30초 주기를 사용합니다. 인증 앱과 서버는 시간을 자동으로 동기화하세요. 아래 예시는 사용자 전용 파일에 키를 보관한 경우입니다.

```powershell
$admin = Get-Content "$env:LOCALAPPDATA\skueat-admin\admin-credentials.json" -Raw | ConvertFrom-Json
$otpKey = (Get-Content "$env:LOCALAPPDATA\skueat-admin-mfa\skueat-authenticator-key.txt" -Raw).Trim()
@("ADMIN_USERNAME=$($admin.username)", "ADMIN_PASSWORD_HASH=$($admin.password_hash)", "ADMIN_TOTP_SECRET=$otpKey") | flyctl secrets import -a skueat --stage
Remove-Variable admin, otpKey
```

변경한 Secrets는 다음 배포에 적용합니다. 최고 관리자 세션은 4시간 동안 유지되며 로그아웃하거나 비밀번호 해시 또는 인증 키를 바꾸면 만료됩니다. 인증 앱을 잃어버리면 배포 권한이 있는 관리자가 키를 교체하고 다시 등록합니다.

관리자 로그인과 변경 요청에는 Origin 및 CSRF 검사를 적용합니다. 로그인 실패는 IP별로 분당 10회까지 허용합니다. 제한 정보는 서버 한 대의 메모리에 최대 1,024개까지 저장하므로 재시작하면 초기화됩니다. Fly 환경에서는 Fly Proxy가 전달하는 `Fly-Client-IP`를 사용합니다.

</details>

<details>
<summary>리뷰 관리와 이용 통계</summary>

- 리뷰를 숨기거나 복원할 때는 사유를 입력합니다. 숨긴 리뷰는 공개 목록과 평균 평점에서 제외하고 원문과 관리 이력은 보존합니다. 낮은 별점만으로 리뷰를 숨기지 않습니다.
- 대시보드에서 최근 7일, 30일, 90일의 방문 추이, 검색어, 카테고리, 식당 상세 조회, 길찾기, 룰렛, 유입 경로를 확인합니다.
- 방문자 수는 90일 쿠키 기준의 브라우저 수로 추정합니다. 관리자 접속은 제외하며 IP, 위치, 계정과 이용 기록을 연결하지 않습니다. 원시 이벤트는 90일간 보관하며 **설정 → 이용 통계 수집 끄기**로 수집을 거부할 수 있습니다.
- 검색 제출과 식당 클릭은 따로 집계합니다. 길찾기 클릭만으로 실제 방문을 확인할 수 없습니다. 브라우저 차단과 네트워크 오류 등으로 누락될 수 있어 운영 참고용으로만 사용합니다.

</details>

## 개발 문서

공개 리뷰 API는 최신순으로 최대 10건씩 JSON 배열을 반환합니다. 응답 헤더에 `X-Next-Cursor`가 있으면 그 값을 다음 요청의 `before`에 넣습니다. 예를 들어 값이 `34`이면 `/api/reviews?restaurant_id=1&before=34`로 이어서 조회합니다. 헤더가 없으면 마지막 페이지입니다. 한 줄 평 길이는 화면과 서버에서 동일하게 유니코드 코드 포인트 기준으로 셉니다.

<details>
<summary>주요 API와 접근 권한</summary>

| 메서드 | 경로 | 기능 | 접근 권한 |
| --- | --- | --- | --- |
| GET | `/api/restaurants?category=일식&search=라멘` | 분류와 검색어로 식당 조회 | 공개 |
| GET | `/api/restaurants/random` | 전체 식당 중 한 곳 추천 | 공개 |
| GET | `/api/reviews?restaurant_id=1` | 식당별 최신 리뷰 10개 조회 | 공개 |
| POST | `/api/rate` | 별점과 한 줄 평 등록(최대 300자) | 로그인 회원 |
| GET | `/login/kakao`, `/auth/kakao/callback` | 카카오 로그인 시작과 콜백 | 공개 |
| POST | `/logout` | 로그아웃 | 같은 출처 |
| POST | `/api/account/email-code`, `/api/account/register`, `/api/account/login` | 이메일 인증, 가입, 로그인 | 같은 출처 |
| GET | `/api/admin/stats?days=7` | 이용 통계 조회 | 운영자·최고 관리자 |
| GET | `/api/admin/reviews`, `/api/admin/audit` | 리뷰 및 관리 이력 조회 | 운영자·최고 관리자 |
| POST | `/api/admin/reviews/:id/moderation` | 리뷰 숨김·복원 | 운영자·최고 관리자 |
| GET | `/api/admin/users`, `/api/admin/user-role-audit` | 회원 및 권한 변경 이력 조회 | 최고 관리자 |
| POST | `/api/admin/users/:id/role` | 운영 권한 부여·회수 | 최고 관리자 |

`POST /logout`과 `POST /api/rate`는 `APP_DOMAIN`과 일치하는 `Origin` 헤더가 필요합니다. `POST /api/rate`는 `application/x-www-form-urlencoded` 형식의 폼 필드 `restaurant_id`와 `score`(1~5)를 필수로 받습니다. `comment`(최대 300자), `author_type`, `custom_name`은 선택입니다. 이메일 계정 API는 같은 출처에서 보낸 JSON 요청을 받습니다.

</details>

- [관리자 접근과 2단계 인증](docs/admin-access-spec.md)
- [리뷰 관리와 이용 통계](docs/admin-analytics-spec.md)
- [회원과 운영자 권한](docs/user-management-spec.md)
- [이메일 가입과 로그인 명세](docs/email-account-spec.md)
- [매장 메뉴 확인 기록](docs/restaurant-menu-check.md)
