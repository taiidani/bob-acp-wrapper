# Bob Shell ACP Wrapper

A Go-based wrapper that enables Bob Shell 1.0's `--experimental-acp` mode to work correctly with ACP-compliant clients like Zed IDE by filtering debug output and consolidating fragmented thinking chunks.

> [!WARNING]
> Here be dragons! This is a proof-of-concept wrapper. Use at your own risk. It is not officially supported by Bob Shell or Zed.
>
> Additionally, this wrapper is designed for Bob Shell 1.x and will likely not work with future versions.

> [!WARNING]
> This wrapper is not a full ACP implementation. It only addresses specific issues with Bob Shell's `--experimental-acp` mode.
> There are additional issues not addressed such as tool calling which cause the experience to still be suboptimal.

## Problem Solved

Bob Shell's `--experimental-acp` flag has two issues that prevent proper ACP integration:

1. **Debug Output Pollution**: Mixes stderr debug logs with JSON-RPC messages on stdout
2. **Fragmented Thinking Chunks**: Streams thinking content word-by-word, creating dozens of separate "Thinking" blocks in clients like Zed

This wrapper:
- ✅ Filters non-JSON output (debug logs, authentication messages)
- ✅ Validates and forwards only proper JSON-RPC 2.0 messages
- ✅ Consolidates fragmented `agent_thought_chunk` updates into single coherent blocks
- ✅ Supports string UUIDs for message IDs (Zed compatibility)
- ✅ Keeps stdin open to maintain Bob Shell's session

## Installation

### Prerequisites

- Go 1.26 or later (or [Mise](https://mise.jdx.dev/))
- Bob Shell 1.x installed and in PATH (`bob` command available)
- `BOBSHELL_API_KEY` environment variable set

### Build

```bash
cd bob-acp-wrapper
go build -o bob-acp-wrapper
```

The binary will be created at `./bob-acp-wrapper`.

## Usage

### With Zed IDE

Add to your Zed `settings.json`:

```json
{
  "agent_servers": {
    "bob-shell": {
      "type": "custom",
      "command": "/absolute/path/to/bob-acp-wrapper",
      "env": {
        "BOBSHELL_API_KEY": "your-api-key-here"
      }
    }
  }
}
```

**Important**: Use the absolute path to the wrapper binary.

If you have installed Bob Shell through Mise, you may need to add `mise exec` as an intermediary to ensure Bob is found.

The below snippet assumes Bob Shell has been installed into your Node 26.4.0 installation, and that you want debug loggins enabled:

```json
{
  "agent_servers": {
    "bob-shell": {
      "type": "custom",
      "command": "mise",
      "args": [
        "exec",
        "node@26.4.0",
        "--",
        "/absolute/path/to/bob-acp-wrapper/bob-acp-wrapper",
      ],
      "env": {
        "BOBSHELL_API_KEY": "your-api-key-here",
        "BOB_ACP_WRAPPER_LOG": "/absolute/path/to/bob-acp-wrapper/bob-acp-wrapper.log",
        "BOB_ACP_DEBUG": "1",
      },
    }
  }
}
```

### Standalone Testing

```bash
# Set your API key
export BOBSHELL_API_KEY="your-key"

# Run the wrapper (it will start Bob Shell internally)
./bob-acp-wrapper

# Send JSON-RPC messages via stdin
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}' | ./bob-acp-wrapper
```

## How It Works

### Architecture

```
┌─────────────┐         ┌──────────────────┐         ┌─────────────┐
│   Client    │◄───────►│  ACP Wrapper     │◄───────►│  Bob Shell  │
│  (e.g. Zed) │  stdin/ │  (this program)  │  stdin/ │  --exp-acp  │
│             │  stdout │                  │  stdout │             │
└─────────────┘         └──────────────────┘         └─────────────┘
                               │
                               │ filters
                               ▼
                        ┌──────────────┐
                        │   stderr     │
                        │ (debug logs) │
                        └──────────────┘
```

### Thinking Consolidation

Bob Shell streams thinking content incrementally as `agent_thought_chunk` updates:

**Before (Bob Shell raw output):**
```json
{"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"**Responding"}}}}
{"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"**Responding to"}}}}
{"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"**Responding to user"}}}}
... (50+ more messages)
```

**After (Wrapper output):**
```json
{"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"**Responding to user greeting**\nThe user is asking me to reply if I can hear them. This is a simple acknowledgment request. I should respond directly and confirm that I'm ready to help."}}}}
```

The wrapper:
1. Buffers all `agent_thought_chunk` messages
2. Accumulates the text content
3. Flushes as a single consolidated message when:
   - A `tool_call` update is received (thinking → action transition)
   - The `</thinking>` tag is detected in message chunks
4. Passes through all other messages unchanged

### Message Filtering

The wrapper validates each line from Bob Shell's stdout:

1. **Parse as JSON**: Must be valid JSON
2. **Validate JSON-RPC**: Must have `"jsonrpc": "2.0"` and either `method` or `result`/`error`
3. **Consolidate thinking**: Buffer `agent_thought_chunk` updates
4. **Emit**: Forward valid messages to stdout

Non-JSON lines (debug output, logs) are silently dropped.

## Environment Variables

| Variable | Purpose | Default |
|----------|---------|---------|
| `BOBSHELL_API_KEY` | **Required**. Bob Shell API key for authentication | (none) |
| `BOB_ACP_WRAPPER_LOG` | Optional. Path to log file for debugging | (none) |
| `BOB_ACP_DEBUG` | Optional. Enable debug output to stderr (`1` = enabled) | `0` |

### Logging Example

```bash
export BOB_ACP_WRAPPER_LOG="$HOME/bob-wrapper.log"
export BOB_ACP_DEBUG=1
./bob-acp-wrapper
```

Log format:
```
[CLIENT->WRAPPER] {"jsonrpc":"2.0","id":"abc-123","method":"initialize",...}
[BOB->WRAPPER] {"jsonrpc":"2.0","id":"abc-123","result":{...}}
[WRAPPER->CLIENT] {"jsonrpc":"2.0","id":"abc-123","result":{...}}
[BOB-STDERR] Attempting to refresh BFF token...
```

## Troubleshooting

### Wrapper doesn't start

**Check Bob Shell is installed:**
```bash
which bob
bob --version
```

**Check API key is set:**
```bash
echo $BOBSHELL_API_KEY
```

### Zed shows "Loading" forever

1. **Enable logging** in Zed settings and wrapper:
   ```json
   {
     "agent_servers": {
       "bob-shell": {
         "env": {
           "BOB_ACP_WRAPPER_LOG": "/tmp/bob-wrapper.log",
           "BOB_ACP_DEBUG": "1"
         }
       }
     }
   }
   ```

2. **Check the log file** for errors:
   ```bash
   tail -f /tmp/bob-wrapper.log
   ```

3. **Verify initialize response** - should see:
   ```
   [CLIENT->WRAPPER] {"jsonrpc":"2.0","id":"...","method":"initialize",...}
   [BOB->WRAPPER] {"jsonrpc":"2.0","id":"...","result":{"protocolVersion":1,...}}
   [WRAPPER->CLIENT] {"jsonrpc":"2.0","id":"...","result":{"protocolVersion":1,...}}
   ```

### Thinking still appears fragmented

This should no longer happen with the consolidation logic. If you still see fragmented thinking:

1. **Check wrapper version**: Rebuild to ensure you have the latest code
2. **Enable debug logging**: Set `BOB_ACP_DEBUG=1` and check for "Buffered thinking chunk" messages
3. **Verify consolidation**: Look for "Flushed consolidated thinking" in debug output

### Bob Shell exits immediately

The wrapper keeps stdin open to Bob Shell. If Bob exits:

1. **Check API key**: Invalid key causes immediate exit
2. **Check logs**: Look for authentication errors in `BOB-STDERR` lines
3. **Test Bob directly**: Run `bob --experimental-acp` manually to verify it works

## Development

### Project Structure

```
bob-acp-wrapper/
├── main.go              # Main wrapper implementation
├── go.mod               # Go module definition
├── README.md            # This file
└── TROUBLESHOOTING.md   # Detailed debugging guide
```

### Key Components

- **JSONRPCMessage**: Struct for parsing/validating JSON-RPC 2.0 messages
- **MessageQueue**: Tracks pending requests (currently unused, reserved for future ordering)
- **ThinkingBuffer**: Accumulates and consolidates fragmented thinking chunks
- **main()**: Spawns Bob Shell, proxies stdin/stdout, filters output

### Testing Changes

```bash
# Rebuild
go build -o bob-acp-wrapper

# Test with logging
export BOBSHELL_API_KEY="your-key"
export BOB_ACP_WRAPPER_LOG="/tmp/test.log"
export BOB_ACP_DEBUG=1

# Send test message
echo '{"jsonrpc":"2.0","id":"test-1","method":"initialize","params":{"protocolVersion":1}}' | ./bob-acp-wrapper

# Check output
cat /tmp/test.log
```

## License

MIT License - see [LICENSE](LICENSE) file for details.

## Related Documentation

- [ACP Protocol Specification](https://modelcontextprotocol.io/docs/concepts/architecture)
- [Bob Shell Documentation](https://bob.ibm.com/docs)
- [Zed Agent Configuration](https://zed.dev/docs/assistant/configuration)
