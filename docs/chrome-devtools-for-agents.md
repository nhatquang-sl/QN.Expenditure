# [Supercharge your AI coding workflow with Chrome DevTools for agents](https://www.youtube.com/watch?v=1AD81ZselPk)

[How to set up Chrome DevTools for agents](https://www.youtube.com/watch?v=hokTkVqKujY)

## install

```
claude mcp add chrome-devtools --scope project npx chrome-devtools-mcp@latest
```

## configuration file

Generates configuration file

```json
{
  "mcpServers": {
    "chrome-devtools": {
      "command": "npx",
      "args": ["chrome-devtools-mcp@latest"]
    }
  }
}
```

- Claude code: `.mcp.json`
- VSCode: `.vscode/mcp.json`

## available debugging tools

- **Input automation**: click, drag, fill, hover, press_key
- **Navigation automation**: new_page, navigate_page, list_pages
- **Emulation**: emulate, resize_page
- **Performance**: performance_trace, take_memory_snapshot
- **Network**: get_network_requests
- **Debugging**: lighthouse_audit, take_screenshot

## configuration options

- --autoConnect
- --browserUrl
- --wsEndpoint
- --wsHeaders
- --headless
- --executeablePath
- --isolated
- --userDataDir
- --channel
- --logFile
- --viewport
- --categoryEmulation
- --categoryPerformance
- --categoryNetwork
- --performanceCrux
- --slim

`go to developer.chrome.com and run a Lighthouse audit. Tell me about the results`

`go to localhost:3000/admin and login with user admin and pass admin. Create a new page title "Hello from DevTools MCP" and save it`

## use cases

### Example 1: Automatically fix complex UI flows

`Go to localhost:4321/signup, debug and fix the error when signing up with test and 1234`

This example combines `input automation`, `network` and `navigation automation`.

[How CyberAgent achieved fully automated runtime error fixing using Chrome DevTools MCP](https://developer.chrome.com/blog/autofix-runtime-devtools-mcp)

### Example 2: Validate one-off bugs

`Go to developer.chrome.com. Check the same navigation items are visible on desktop, tablet and mobile viewports.`

This example combines `emulation` and `debugging`

### Example 3: Scale your expertise

`Go to localhost:4321, run a Performance trace and act on all findings`
`Go to localhost:4321, run an Accessbility Lighthouse audit and act on all findings`
`Go to localhost:4321, run a SEO Lighhouse audit and act on all findings`

This example combines `performance` and `debugging`

- `performance`: _performance_start_trace_, _performance_analyze_insight_
- `debugging`: _lighthouse_audit_
