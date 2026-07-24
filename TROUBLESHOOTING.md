# Troubleshooting Guide for Bob Shell ACP Wrapper

This guide helps diagnose and fix issues when using the Bob Shell ACP wrapper with Zed IDE or other ACP clients.

## Quick Diagnostics

### 1. Enable Logging

Add to your Zed `settings.json`:

```json
{
  "agent_servers": {
    "bob-shell": {
      "type": "custom",
      "command": "/absolute/path/to/bob-acp-wrapper",
      "env": {
        "BOBSHELL_API_KEY": "your-api-key-here",
        "BOB_ACP_WRAPPER_LOG": "/tmp/bob-wrapper.log",
        "BOB_ACP_DEBUG": "1"
      }
    }
  }
}
```

### 2. Check the Log File

```bash
tail -f /tmp/bob-wrapper.log
```

Look for these patterns:

**Successful initialization:**
```
[CLIENT->WRAPPER] {"jsonrpc":"2.0","id":"...","method":"initialize",...}
[BOB->WRAPPER] {"jsonrpc":"2.0","id":"...","result":{"protocolVersion":1,...}}
[WRAPPER->CLIENT] {"jsonrpc":"2.0","id":"...","result":{"protocolVersion":1,...}}
```

**Thinking consolidation working:**
```
[DEBUG] Buffered thinking chunk: "**Responding"
[DEBUG] Buffered thinking chunk: " to"
[DEBUG] Buffered thinking chunk: " user"
[DEBUG] Flushed consolidated thinking (150 chars)
```

## Common Issues

### Issue: Zed Shows "Loading" Forever

**Symptoms:**
- Zed assistant panel shows "Loading..." indefinitely
- No error messages visible
- Log file shows initialize request but no response

**Diagnosis:**

1. **Check if Bob Shell is in PATH:**
   ```bash
   which bob
   # Should output: /path/to/bob
   ```

2. **Check API key is set:**
   ```bash
   echo $BOBSHELL_API_KEY
   # Should output your API key
   ```

3. **Check log file for errors:**
   ```bash
   grep "ERROR\|Failed\|error" /tmp/bob-wrapper.log
   ```

**Solutions:**

- **Bob not found**: Install Bob Shell or add to PATH
- **API key missing**: Set `BOBSHELL_API_KEY` in Zed settings
- **Permission denied**: Make wrapper executable: `chmod +x bob-acp-wrapper`
- **Wrong path**: Use absolute path in Zed settings

### Issue: Thinking Appears Fragmented

**Symptoms:**
- Multiple "Thinking" blocks appear one after another
- Each block contains only a few words
- Response feels choppy

**This should be fixed** by the thinking consolidation logic. If you still see this:

**Diagnosis:**

1. **Check wrapper version:**
   ```bash
   ./bob-acp-wrapper --version 2>&1 | head -1
   # Should show recent build
   ```

2. **Check debug log for consolidation:**
   ```bash
   grep "Buffered thinking chunk\|Flushed" /tmp/bob-wrapper.log
   ```

**Solutions:**

- **Old wrapper**: Rebuild with `go build -o bob-acp-wrapper`
- **Consolidation not working**: Check debug output shows buffering
- **Still fragmented**: File an issue with log excerpt

### Issue: Bob Shell Exits Immediately

**Symptoms:**
- Wrapper starts but Bob Shell exits right away
- Log shows Bob starting but then "Bob Shell exited"
- No responses to requests

**Diagnosis:**

1. **Test Bob Shell directly:**
   ```bash
   export BOBSHELL_API_KEY="your-key"
   bob --experimental-acp
   # Should stay running, waiting for input
   ```

2. **Check authentication in log:**
   ```bash
   grep "BFF token\|authentication\|401\|403" /tmp/bob-wrapper.log
   ```

**Solutions:**

- **Invalid API key**: Get a new key from Bob Shell settings
- **Expired token**: Bob Shell will auto-refresh if key is valid
- **Network issues**: Check internet connectivity

### Issue: No Response to Prompts

**Symptoms:**
- Initialize works (Zed shows Bob Shell is ready)
- Sending prompts shows no response
- Log shows request but no response from Bob

**Diagnosis:**

1. **Check if Bob is processing:**
   ```bash
   grep "session/prompt" /tmp/bob-wrapper.log
   # Should show CLIENT->WRAPPER and BOB->WRAPPER entries
   ```

2. **Check for errors in stderr:**
   ```bash
   grep "BOB-STDERR" /tmp/bob-wrapper.log | tail -20
   ```

**Solutions:**

- **Bob Shell hung**: Restart Zed to restart wrapper
- **API rate limit**: Wait and try again
- **Session expired**: Create new session (restart Zed)

### Issue: Responses Cut Off or Incomplete

**Symptoms:**
- Bob starts responding but stops mid-sentence
- Tool calls show "in_progress" but never complete
- Log shows partial responses

**Diagnosis:**

1. **Check for Bob Shell exit:**
   ```bash
   grep "Bob Shell exited" /tmp/bob-wrapper.log
   ```

2. **Check for pipe errors:**
   ```bash
   grep "Error writing\|Error reading" /tmp/bob-wrapper.log
   ```

**Solutions:**

- **Stdin closed**: Wrapper keeps stdin open; check for client disconnect
- **Bob crashed**: Check Bob Shell logs for crashes
- **Network timeout**: Increase timeout if using remote Bob Shell

## Advanced Debugging

### Enable Full Debug Output

```bash
export BOB_ACP_DEBUG=1
export BOB_ACP_WRAPPER_LOG="/tmp/bob-debug.log"
./bob-acp-wrapper
```

This logs:
- Every message between client, wrapper, and Bob Shell
- Thinking chunk buffering and consolidation
- JSON parsing and validation results
- Stderr output from Bob Shell

### Test Wrapper Standalone

```bash
# Terminal 1: Start wrapper with logging
export BOBSHELL_API_KEY="your-key"
export BOB_ACP_WRAPPER_LOG="/tmp/test.log"
export BOB_ACP_DEBUG=1
./bob-acp-wrapper

# Terminal 2: Send test messages
echo '{"jsonrpc":"2.0","id":"test-1","method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}' | nc localhost 12345

# Terminal 3: Watch log
tail -f /tmp/test.log
```

### Verify JSON-RPC Messages

All messages should be valid JSON-RPC 2.0:

```json
{
  "jsonrpc": "2.0",
  "id": "string-or-number",
  "method": "method_name",
  "params": { ... }
}
```

Or responses:

```json
{
  "jsonrpc": "2.0",
  "id": "string-or-number",
  "result": { ... }
}
```

### Check Thinking Consolidation

Look for this pattern in debug log:

```
[DEBUG] Buffered thinking chunk: "**Summary"
[DEBUG] Buffered thinking chunk: "**Summary**"
[DEBUG] Buffered thinking chunk: "**Summary**\nThinking"
[DEBUG] Buffered thinking chunk: "**Summary**\nThinking content"
[DEBUG] Flushed consolidated thinking (250 chars)
[WRAPPER->CLIENT] {"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"text":"**Summary**\nThinking content here"}}}}
```

## Performance Issues

### High CPU Usage

**Cause**: Rapid message processing or large responses

**Solutions:**
- Normal during active use
- Should drop to near-zero when idle
- If constantly high, check for message loops

### High Memory Usage

**Cause**: Large thinking buffers or message queues

**Solutions:**
- Wrapper uses minimal memory (<10MB typical)
- If >100MB, check for memory leaks (file an issue)
- Restart wrapper to clear buffers

## Getting Help

If issues persist:

1. **Collect diagnostics:**
   ```bash
   # Enable full logging
   export BOB_ACP_DEBUG=1
   export BOB_ACP_WRAPPER_LOG="/tmp/bob-full.log"
   
   # Reproduce issue
   # ... use Zed normally ...
   
   # Collect log excerpt (last 100 lines)
   tail -100 /tmp/bob-full.log > issue-log.txt
   ```

2. **Include in report:**
   - Wrapper version (`git rev-parse HEAD` in wrapper directory)
   - Bob Shell version (`bob --version`)
   - Zed version (Help → About Zed)
   - Operating system
   - Log excerpt showing the issue
   - Steps to reproduce

3. **File an issue** with the collected information

## Known Limitations

1. **Thinking consolidation timing**: Flushes on `tool_call` or `</thinking>` tag. If Bob Shell changes its output format, consolidation may need updates.

2. **Message ordering**: Currently passes messages through in order received. Future versions may add reordering for out-of-order responses.

3. **Error recovery**: If Bob Shell crashes, wrapper exits. Client must restart the wrapper.

4. **Session persistence**: Each wrapper instance is a new Bob Shell session. No session restoration across restarts.

## Useful Commands

```bash
# Check if wrapper is running
ps aux | grep bob-acp-wrapper

# Kill stuck wrapper
pkill -f bob-acp-wrapper

# Test Bob Shell directly
bob --experimental-acp

# Validate JSON-RPC message
echo '{"jsonrpc":"2.0","id":1,"method":"test"}' | jq .

# Monitor wrapper in real-time
tail -f /tmp/bob-wrapper.log | grep -E "CLIENT|BOB|WRAPPER"

# Count thinking chunks buffered
grep "Buffered thinking chunk" /tmp/bob-wrapper.log | wc -l

# See consolidation events
grep "Flushed" /tmp/bob-wrapper.log
```