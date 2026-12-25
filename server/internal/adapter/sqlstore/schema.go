package sqlstore

// schemaPostgres と、schemaSQLite は、表の定義。起動時に、なければ作る。あらかじめ入れる行は、ない(RL-32)。
// 2つの定義は、同じである。違いは、次の2点だけである。
//   - PostgreSQL で、整数の列を、64ビットの型にし、conversations の id を、自動で採番する列にする
//     (SQLite では、INTEGER PRIMARY KEY が、64ビットで、自動で採番される)。
//   - PostgreSQL で、既にある利用者の表に、profile_updated_at_ms の列がなければ、加える(ADR-0029)。SQLite の保管データは、
//     起動のたびに新しく作るため、要らない。
//
// 表と列を、加える・変えるときは、両方を直す。
//
//   - users の、連絡先と、識別名の、重複を許さない制約が、重複を防ぐ(RL-07、RL-08、CC-10)。値は、揃えた形で入る(RL-06)。
//   - users の profile_updated_at_ms は、プロフィールの、更新の日時である。一度も変更していない利用者は、0 である(ADR-0029)。
//   - applications の主キー(連絡先)が、同じ連絡先の、有効な申し込みを、1つにする(RL-04)。
//   - secret_resets の主キー(利用者)が、同じ利用者の、有効な、再設定の資格を、1つにする(SR-04)。
//   - contact_changes の主キー(利用者)が、同じ利用者の、確認を待つ変更を、1つにする(CC-05)。新しい連絡先の列には、
//     重複を許さない制約を、置かない。2人の利用者が、同じ連絡先への変更を、ともに求められるためである(CC-10)。
//   - 資格の列(credential_digest)には、変換した値だけが入る(RL-26)。
//   - conversations の user_low、user_high は、domain.Pair が並べ直した順の、2人のIDである。
//     2人の組の、重複を許さない制約が、同じ2人の間の会話を、1つにする(WS-06)。id は、このパッケージの外に出さない。
//   - messages の主キー(会話と、位置)が、会話の順序を定め、最新から、件数を限って取得するための索引になる(WS-15)。
//   - 送信者と、送信の識別子の組の、重複を許さない制約が、同じ送信を、1つにする(WS-11)。
//   - 時刻(sent_at_ms、expires_at_ms、profile_updated_at_ms)は、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で持つ(WS-D3)。
const schemaPostgres = `
CREATE TABLE IF NOT EXISTS users (
  id                    TEXT PRIMARY KEY,
  contact               TEXT NOT NULL UNIQUE,
  handle                TEXT NOT NULL UNIQUE,
  display_name          TEXT NOT NULL,
  secret_hash           TEXT NOT NULL,
  profile_updated_at_ms BIGINT NOT NULL DEFAULT 0
);

ALTER TABLE users ADD COLUMN IF NOT EXISTS profile_updated_at_ms BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS applications (
  contact           TEXT PRIMARY KEY,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  credential_digest TEXT PRIMARY KEY,
  mark              TEXT NOT NULL UNIQUE,
  user_id           TEXT NOT NULL REFERENCES users (id),
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS secret_resets (
  user_id           TEXT PRIMARY KEY REFERENCES users (id),
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS contact_changes (
  user_id           TEXT PRIMARY KEY REFERENCES users (id),
  new_contact       TEXT NOT NULL,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS conversations (
  id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)
);

CREATE TABLE IF NOT EXISTS messages (
  conversation_id BIGINT NOT NULL REFERENCES conversations (id),
  position        BIGINT NOT NULL,
  sender_id       TEXT NOT NULL,
  send_id         TEXT NOT NULL,
  body            TEXT NOT NULL,
  sent_at_ms      BIGINT NOT NULL,
  PRIMARY KEY (conversation_id, position),
  UNIQUE (sender_id, send_id)
);
`

const schemaSQLite = `
CREATE TABLE IF NOT EXISTS users (
  id                    TEXT PRIMARY KEY,
  contact               TEXT NOT NULL UNIQUE,
  handle                TEXT NOT NULL UNIQUE,
  display_name          TEXT NOT NULL,
  secret_hash           TEXT NOT NULL,
  profile_updated_at_ms INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS applications (
  contact           TEXT PRIMARY KEY,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  credential_digest TEXT PRIMARY KEY,
  mark              TEXT NOT NULL UNIQUE,
  user_id           TEXT NOT NULL REFERENCES users (id),
  expires_at_ms     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS secret_resets (
  user_id           TEXT PRIMARY KEY REFERENCES users (id),
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS contact_changes (
  user_id           TEXT PRIMARY KEY REFERENCES users (id),
  new_contact       TEXT NOT NULL,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS conversations (
  id        INTEGER PRIMARY KEY,
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)
);

CREATE TABLE IF NOT EXISTS messages (
  conversation_id INTEGER NOT NULL REFERENCES conversations (id),
  position        INTEGER NOT NULL,
  sender_id       TEXT NOT NULL,
  send_id         TEXT NOT NULL,
  body            TEXT NOT NULL,
  sent_at_ms      INTEGER NOT NULL,
  PRIMARY KEY (conversation_id, position),
  UNIQUE (sender_id, send_id)
);
`
