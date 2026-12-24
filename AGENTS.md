# Canal 에이전트 규칙

Canal은 forge의 Wails v2 데스크톱 클라이언트다. forge JSON API를 부르고,
타입은 forge Go 모듈의 것을 쓴다.

- 이 저장소는 한국어를 쓰는 사람이 읽는다. 코드 주석, 문서, 커밋 메시지,
  풀 리퀘스트 글은 한국어로 쓴다. 이름, 에러 메시지, 앱 화면에 나오는
  글자는 영어로 둔다.
- `go build`에는 `frontend/dist`가 필요하다. gitignore되어 있고, 빈
  `index.html` 하나면 충분하다.
- 바인딩된 Go 메서드를 바꾼 뒤에는 `wails generate module`을 실행하고,
  이어서 `frontend`에서 `npx tsc --noEmit`을 실행한다.
- `wails generate module`은 `frontend/wailsjs/runtime/package.json`의 파일
  모드를 바꾼다. 커밋하기 전에 되돌린다.
- `go vet`은 `app.go`의 오래된 `fmt.Errorf` 때문에 실패한다. `go build`를
  쓴다.
- 같은 이유로 테스트는 `go test -vet=off .`로 실행한다.
