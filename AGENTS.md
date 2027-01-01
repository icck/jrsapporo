# AGENTS.md

## リリース手順

`main` にマージしたら、新しいバージョンタグを付けてプッシュする。

`go install github.com/icck/jrsapporo@latest` は `main` の先頭ではなく、最新のバージョンタグを取得する。タグを付けないと、マージした変更は利用者に届かない。

1. `main` を最新にして、前回のタグからの変更を確認する。

   ```sh
   git switch main && git pull --ff-only && git fetch --tags
   git log --oneline "$(git describe --tags --abbrev=0)"..main
   ```

2. 今回の PR だけでなく、前回のタグ以降の変更全体を見てバージョンを決める。

   - 修正や依存ライブラリの更新だけ: パッチを上げる（例: `v0.2.0` → `v0.2.1`）
   - 機能追加（`feat`）を含む: マイナーを上げる（例: `v0.2.0` → `v0.3.0`）

3. チェックが通ることを確認する。

   ```sh
   go vet ./...
   go test -race ./...
   ```

4. 注釈付きタグを付けてプッシュする。

   ```sh
   git tag -a vX.Y.Z -m "vX.Y.Z"
   git push origin vX.Y.Z
   ```

5. インストールして、付けたバージョンが入ったことを確認する。`GONOPROXY` は、プロキシのキャッシュで古いバージョンが入るのを避けるために付ける。

   ```sh
   GONOPROXY=github.com/icck/jrsapporo go install github.com/icck/jrsapporo@latest
   go version -m "$(which jrsapporo)" | grep jrsapporo
   ```

プッシュ済みのタグは、付け直したり削除したりしない。Go のプロキシに残るため、間違えたときは次のバージョンを出す。
