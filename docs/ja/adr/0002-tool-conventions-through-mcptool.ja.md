# ADR-0002: ツールの作法を nlink-jp/mcptool にする

| 項目 | 値 |
|-------|-----|
| Status | **Accepted**（2026-11-29） |
| Date | 2026-11-29 |
| Binds | ask-llm-mcp |
| Decision makers | nlink-jp maintainers |
| Triggered by | 組織 ADR-031（MCP のツールの作法を 1 つのモジュールに置き、サーバは写すのをやめる）。issue nlink-jp/ask-llm-mcp#2 |

## Context

ADR-0001 で、プロトコル層を nlink-jp/mcp に移した。その上の作法は、data-toolbox-mcp から写したままだった。
- `internal/mcpserver`（`New`・`RegisterTool`・`Tool`・`ToolHandler`、結果と誤りの写し、呼び出しごとの記録）
- `internal/transport`（入出力の入れ物）
- ハンドラの中の厳格な読み取り（`DisallowUnknownFields`）と `argNames`
- `internal/toolerr` の `Error` 型・`New`・`Newf`・`WithDetails`・`Is`
- 起動の差し替え口（`notifyContext`）

ask-llm-mcp は ask-gemini-mcp と組の兄弟で、同じ形で移す（mcptool の移行の方針 §7）。家系 C で、ツールは `ask_llm` 1 本、ジョブも work_dir も持たない。

## Decision

mcptool の移行の方針（`docs/ja/migration.ja.md`、v0.1.6 まで）に従う。このリポに当てはまる項目は次のとおり。

1. **ツールの登録（方針 §2.1）**: `tools.Registry` の各 `Registration` は、記述（`mcptool.Tool`）と、`mcptool.Add` で登録する `Register` を持つ。ハンドラは読み取り済みの `askLLMArgs` を受け取り、答えの文字列を返す。スキーマはいまのまま閉じている。スキーマと構造体の名前の集合は一致していた（登録が確かめる）。`internal/mcpserver`・`internal/transport`・`argNames` は消す。
2. **エラーの型（方針 §1）**: `internal/toolerr` は、コードの定数だけのパッケージになる（`CodeInvalidArguments`・`CodeMissingArgument`・`CodeInternalError` は mcptool の定数を指す）。誤りは `mcptool.NewError`・`Errorf`・`With`・`WithDetails` で作る。
3. **ハンドラとエラー（方針 §2.2）**:

| 失敗 | いま | これから | details |
|---|---|---|---|
| `prompt` が無い・`null` | `invalid_arguments`（「prompt must not be empty」） | `missing_argument`（mcptool の `missing required argument "prompt"`） | `argument: "prompt"` |
| `prompt` が空・空白だけ | `invalid_arguments` | `invalid_arguments`（文はいまのまま） | `argument: "prompt"`（いまは無い） |
| 未知の名前・大文字小文字の違う名前・型の誤り | `invalid_arguments`（`invalid arguments: json: unknown field "…"` など） | `invalid_arguments`（mcptool の `unknown argument "…"`・`argument "…" must be …`） | `argument: <名前>`（いまは無い） |
| 上流の失敗（`upstream_error`・`upstream_timeout`、要求を組めない `internal_error`） | いまのまま | いまのまま | いまのまま |
| コードの無い誤り | コードの無い平文の isError | `internal_error`（mcptool）の JSON | — |

   - 答えは、これまでどおり平文の text block 1 つで返す（`mcptool.Text`）。
   - 呼び出しごとの記録（始まりを Debug、結果と所要時間を Info。文言はいまのまま）は、`internal/mcpserver` の `call` から `tools` の `answered` に移す。ただし、mcptool が引数の読み取りで断った呼び出し（欠け・未知の名前・型の誤り）はハンドラに届かないので、記録に出なくなる（いままでは `tool call failed` を Info で出していた）。記録に残るのは、ハンドラが受けた呼び出し（空の prompt の断りを含む）である。読み取りをハンドラに戻すと写しが戻るので、そうはしない。
4. **起動（方針 §2.3）**: `run` は `mcptool.New` でサーバを作り、`Registry` の順に登録して、`serve.Run` で動かす（入出力は、試験が差し替える `serveStdin`・`serveStdout`）。信号の試験は `serve.NotifyContext` の差し替え口で行う。ログは、これまでどおり `run` が作る slog（stderr）を `mcptool.Options{Logger}` に渡す。mcptool の既定の選択肢（`Workers` 1、`QueueDepth` 256）は、いままでの値と同じである（ADR-0001 の決定 3）。instructions は、これまでどおり出さない。
5. **試験（方針 §5）**:
   - ツールの試験は、偽の相手の上に組んだサーバを `tooltest` で開いて行う。
   - `tooltest.ProbeMatrix` と `tooltest.SchemaContract` を 1 本ずつ置く（パスを返すツールは無い）。
   - 断り 7 通り（空・空白だけ 3 通り、欠け、未知の名前、大文字小文字の違う名前、型の誤り）は、答えを全体（コード・文・details）で比べ、相手に何も届かないことも確かめる。上流の失敗はコード・文・details を、コードの無い誤りは `internal_error` を、全体で比べる。答えがそのままの平文で届くこと、prompt がそのまま相手に渡ること、呼び出しの記録（始まり・結果・所要時間・大きさ・誤り）、取り消しが相手の呼び出しまで届くこと、`run` のロガーに mcptool の警告が届くことも比べる。
   - 移行の前後は `mcpsnap` v0.1.6 で突き合わせる（前の記録は v0.3.0 をタグから組んだもの。仮のモデル名と、閉じた手元のポートを指す base_url で、送る呼び出しはどれも引数の読み取りで断られ、相手への要求は起きない）。e2e（手元の偽の相手に当てる、課金の無いもの）は通る。
6. **依存**: `github.com/nlink-jp/mcptool` v0.1.6 を足す（下限は v0.1.1。ADR-031 §3）。`github.com/nlink-jp/mcp` は v0.4.0 になる（mcptool が求める）。
7. **版**: minor を上げる（v0.4.0）。

## 外から見える変化（mcptool の詳細設計 §5.1 から）

- 誤りの文の `<`・`>`・`&` が逃がされずに届く。`\u003c`・`\u003e`・`\u0026` ではなく、そのまま届く。値は同じ。具体的には、上流の誤りの文（相手の誤りの本文など）、呼び出し側の名前を引用する mcptool の `unknown argument "…"`、`internal_error` の文（Go の誤りの文）である。答えの値は、いままでも平文で、そのまま届いていた（送るバイトでは、いままでの `json.Marshal` が答えの `<` などを逃がしていたので変わるが、どの JSON クライアントにも値は同じに見える）。
- 引数の誤りに `details.argument` が入る。`prompt` の欠けは `missing_argument` になる。未知の名前・型の誤り・欠けの文言は上の 3 のとおりになる。
- コードの無い誤りは、平文ではなく `internal_error` の JSON になる。
- 誤りが重なった呼び出しで、最初に返す誤りが変わりうる（未知 → 必須 → 型の順）。

これらの変化は 1 つのコミットにまとめる。どれも殻を mcptool に替えたことから生じ、ほかと切り離しては得られない。

## 見つけた不具合（移行で閉じる）

- コードを持たない誤りが、構造化されない平文で返っていた。`internal_error` の JSON にした。

## Consequences

- `internal/tools` には、ツールとその検査と記録だけが残る。`internal/toolerr` はコードの一覧だけになる。
- 作法の不具合は mcptool の 1 回の修正で直り、下限を上げれば届く。

## Alternatives considered

| 案 | 採らない理由 |
|---|---|
| `internal/mcpserver` を残し、中で mcptool を呼ぶ | 写しが残る。ADR-031 §6 の検査（`ToolServer` を mcptool の外で作らない）も通らない |
| 呼び出しの記録を mcptool の `LogCalls`（Debug）に任せる | いまの Info の記録（所要時間と大きさ）が、既定の水準では消える。運用者が頼ってきた記録なので、文言と水準を変えずにツールの層に残す |

## References

- 組織 ADR-031、ADR-030、ADR-021 §4
- nlink-jp/mcptool v0.1.6: `docs/ja/migration.ja.md`、`docs/ja/design.ja.md` §5.1
- ADR-0001、ask-gemini-mcp の ADR-0002、data-toolbox-mcp の ADR-0014
- issue nlink-jp/ask-llm-mcp#2
