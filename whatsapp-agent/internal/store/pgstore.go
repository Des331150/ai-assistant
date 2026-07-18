package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ai-assistant/whatsapp-agent/internal/types"
)

type PostgresStore struct {
	db  *sql.DB
	log types.Logger
}

func NewPostgresStore(db *sql.DB, log types.Logger) *PostgresStore {
	return &PostgresStore{db: db, log: log}
}

func (s *PostgresStore) Migrate(ctx context.Context) error {
	schema := `
	CREATE TABLE IF NOT EXISTS conversations (
		id TEXT PRIMARY KEY,
		contact_id TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS turns (
		id TEXT PRIMARY KEY,
		conversation_id TEXT NOT NULL REFERENCES conversations(id),
		state TEXT NOT NULL,
		incoming_message JSONB,
		llm_request TEXT,
		llm_response TEXT,
		tool_calls JSONB,
		tool_results JSONB,
		outgoing_message JSONB,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS summaries (
		conversation_id TEXT PRIMARY KEY REFERENCES conversations(id),
		summary TEXT NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS processed_messages (
		message_id TEXT PRIMARY KEY,
		processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_turns_conversation ON turns(conversation_id, created_at);
	`
	_, err := s.db.ExecContext(ctx, schema)
	if err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	s.log.Info("database schema migrated")
	return nil
}

func (s *PostgresStore) GetConversation(ctx context.Context, contactID string) (*types.Conversation, error) {
	row := s.db.QueryRowContext(ctx,
		"SELECT id, contact_id, created_at, updated_at FROM conversations WHERE contact_id = $1",
		contactID)

	var c types.Conversation
	err := row.Scan(&c.ID, &c.ContactID, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("not found")
	}
	if err != nil {
		return nil, fmt.Errorf("scan conversation: %w", err)
	}
	return &c, nil
}

func (s *PostgresStore) CreateConversation(ctx context.Context, contactID string) (*types.Conversation, error) {
	c := &types.Conversation{
		ID:        "conv_" + contactID,
		ContactID: contactID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	_, err := s.db.ExecContext(ctx,
		"INSERT INTO conversations (id, contact_id, created_at, updated_at) VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO NOTHING",
		c.ID, c.ContactID, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert conversation: %w", err)
	}
	return c, nil
}

func (s *PostgresStore) GetActiveTurn(ctx context.Context, conversationID string) (*types.Turn, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, conversation_id, state, incoming_message, llm_request, llm_response,
		tool_calls, tool_results, outgoing_message, created_at, updated_at
		FROM turns WHERE conversation_id = $1 AND state != $2
		ORDER BY created_at DESC LIMIT 1`,
		conversationID, string(types.TurnStateDelivered))

	turn, err := s.scanTurn(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("scan active turn: %w", err)
	}
	return turn, nil
}

func (s *PostgresStore) CreateTurn(ctx context.Context, turn *types.Turn) error {
	turn.ID = "turn_" + turn.ConversationID + "_" + turn.IncomingMessage.ID
	now := time.Now()
	turn.CreatedAt = now
	turn.UpdatedAt = now

	incomingJSON, err := json.Marshal(turn.IncomingMessage)
	if err != nil {
		return fmt.Errorf("marshal incoming message: %w", err)
	}

	toolCallsJSON, err := json.Marshal(turn.ToolCalls)
	if err != nil {
		return fmt.Errorf("marshal tool calls: %w", err)
	}

	toolResultsJSON, err := json.Marshal(turn.ToolResults)
	if err != nil {
		return fmt.Errorf("marshal tool results: %w", err)
	}

	var outgoingJSON *[]byte
	if turn.OutgoingMessage != nil {
		oj, err := json.Marshal(turn.OutgoingMessage)
		if err != nil {
			return fmt.Errorf("marshal outgoing message: %w", err)
		}
		outgoingJSON = &oj
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO turns (id, conversation_id, state, incoming_message, llm_request, llm_response,
		tool_calls, tool_results, outgoing_message, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		turn.ID, turn.ConversationID, string(turn.State), incomingJSON,
		nullString(turn.LLMRequest), nullString(turn.LLMResponse),
		toolCallsJSON, toolResultsJSON, outgoingJSON,
		turn.CreatedAt, turn.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert turn: %w", err)
	}
	return nil
}

func (s *PostgresStore) UpdateTurn(ctx context.Context, turn *types.Turn) error {
	turn.UpdatedAt = time.Now()

	incomingJSON, err := json.Marshal(turn.IncomingMessage)
	if err != nil {
		return fmt.Errorf("marshal incoming message: %w", err)
	}

	toolCallsJSON, err := json.Marshal(turn.ToolCalls)
	if err != nil {
		return fmt.Errorf("marshal tool calls: %w", err)
	}

	toolResultsJSON, err := json.Marshal(turn.ToolResults)
	if err != nil {
		return fmt.Errorf("marshal tool results: %w", err)
	}

	var outgoingJSON *[]byte
	if turn.OutgoingMessage != nil {
		oj, err := json.Marshal(turn.OutgoingMessage)
		if err != nil {
			return fmt.Errorf("marshal outgoing message: %w", err)
		}
		outgoingJSON = &oj
	}

	_, err = s.db.ExecContext(ctx,
		`UPDATE turns SET state=$1, incoming_message=$2, llm_request=$3, llm_response=$4,
		tool_calls=$5, tool_results=$6, outgoing_message=$7, updated_at=$8
		WHERE id=$9`,
		string(turn.State), incomingJSON,
		nullString(turn.LLMRequest), nullString(turn.LLMResponse),
		toolCallsJSON, toolResultsJSON, outgoingJSON,
		turn.UpdatedAt, turn.ID)
	if err != nil {
		return fmt.Errorf("update turn: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetHistory(ctx context.Context, conversationID string, limit int) ([]types.Turn, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, conversation_id, state, incoming_message, llm_request, llm_response,
		tool_calls, tool_results, outgoing_message, created_at, updated_at
		FROM turns WHERE conversation_id = $1
		ORDER BY created_at ASC LIMIT $2`,
		conversationID, limit)
	if err != nil {
		return nil, fmt.Errorf("query history: %w", err)
	}
	defer rows.Close()

	var turns []types.Turn
	for rows.Next() {
		turn, err := s.scanTurn(rows)
		if err != nil {
			return nil, fmt.Errorf("scan turn: %w", err)
		}
		turns = append(turns, *turn)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}
	return turns, nil
}

func (s *PostgresStore) GetSummary(ctx context.Context, conversationID string) (string, error) {
	var summary string
	err := s.db.QueryRowContext(ctx,
		"SELECT summary FROM summaries WHERE conversation_id = $1",
		conversationID).Scan(&summary)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get summary: %w", err)
	}
	return summary, nil
}

func (s *PostgresStore) SaveSummary(ctx context.Context, conversationID string, summary string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO summaries (conversation_id, summary, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (conversation_id) DO UPDATE SET summary=$2, updated_at=NOW()`,
		conversationID, summary)
	if err != nil {
		return fmt.Errorf("save summary: %w", err)
	}
	return nil
}

func (s *PostgresStore) IsDuplicate(ctx context.Context, messageID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM processed_messages WHERE message_id = $1)",
		messageID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check duplicate: %w", err)
	}
	return exists, nil
}

func (s *PostgresStore) MarkProcessed(ctx context.Context, messageID string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO processed_messages (message_id, processed_at) VALUES ($1, NOW()) ON CONFLICT (message_id) DO NOTHING",
		messageID)
	if err != nil {
		return fmt.Errorf("mark processed: %w", err)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func (s *PostgresStore) scanTurn(row scanner) (*types.Turn, error) {
	var (
		id              string
		conversationID  string
		state           string
		incomingJSON    []byte
		llmRequest      sql.NullString
		llmResponse     sql.NullString
		toolCallsJSON   []byte
		toolResultsJSON []byte
		outgoingJSON    []byte
		createdAt       time.Time
		updatedAt       time.Time
	)

	err := row.Scan(&id, &conversationID, &state, &incomingJSON,
		&llmRequest, &llmResponse, &toolCallsJSON, &toolResultsJSON,
		&outgoingJSON, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}

	turn := &types.Turn{
		ID:             id,
		ConversationID: conversationID,
		State:          types.TurnState(state),
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	}

	if err := json.Unmarshal(incomingJSON, &turn.IncomingMessage); err != nil {
		return nil, fmt.Errorf("unmarshal incoming message: %w", err)
	}

	if llmRequest.Valid {
		turn.LLMRequest = llmRequest.String
	}
	if llmResponse.Valid {
		turn.LLMResponse = llmResponse.String
	}

	if len(toolCallsJSON) > 0 {
		if err := json.Unmarshal(toolCallsJSON, &turn.ToolCalls); err != nil {
			return nil, fmt.Errorf("unmarshal tool calls: %w", err)
		}
	}
	if len(toolResultsJSON) > 0 {
		if err := json.Unmarshal(toolResultsJSON, &turn.ToolResults); err != nil {
			return nil, fmt.Errorf("unmarshal tool results: %w", err)
		}
	}
	if len(outgoingJSON) > 0 {
		var outgoing types.OutgoingMessage
		if err := json.Unmarshal(outgoingJSON, &outgoing); err != nil {
			return nil, fmt.Errorf("unmarshal outgoing message: %w", err)
		}
		turn.OutgoingMessage = &outgoing
	}

	return turn, nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
