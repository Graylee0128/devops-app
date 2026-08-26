# gitops-demo-app

**App Repo**——只放應用程式原始碼、Dockerfile、CI。K8s 部署配置（Kustomize + ArgoCD Application）與完整技術文件在對應的 **GitOps Repo**：[gitops-demo-config](https://github.com/Graylee0128/gitops-demo-config)（含架構圖、實作心得、踩坑紀錄）。

雙 repo 分離是刻意設計，不是隨意拆分——理由見 GitOps Repo 的 README。

## 這是什麼

最小 Go HTTP service，故意把三個健康檢查端點分開，讓 Deployment 的三個 probe 各自對應到有意義的檢查：

| 端點 | 用途 |
|---|---|
| `GET /` | JSON 狀態（version / git sha / hostname），肉眼辨識滾動更新用 |
| `GET /livez` | 存活檢查——只問「process 還在嗎」，不碰任何依賴 |
| `GET /readyz` | 就緒檢查——是否可以接流量 |
| `POST /debug/ready?enabled=false\|true` | **僅供 demo 故障演練**的手動開關，正式環境不該存在這種未授權端點 |

## 本機驗證

```bash
go test ./... -v -cover
go vet ./...

go run .
curl localhost:8080/
curl localhost:8080/livez
curl localhost:8080/readyz
```

## CI

`.github/workflows/ci.yml`：`test` → `build-push`（推 GHCR，tag 用 git SHA）→ `scan-image`（Trivy）→ `bump-manifest`（改 GitOps Repo 的 image tag，觸發 ArgoCD 同步）。

`bump-manifest` 需要一個 fine-grained PAT（只授 `gitops-demo-config` 的 `contents:write`），存成本 repo 的 secret `GITOPS_PAT`——`GITHUB_TOKEN` 天生無法寫入別的 repo，這是 GitHub 的安全設計。
