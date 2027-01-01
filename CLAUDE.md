# Claude Code Instructions for QN.Expenditure

This file provides custom instructions for Claude Code when working on the QN.Expenditure project. For complete coding standards, see [.github/copilot-instructions.md](.github/copilot-instructions.md).

## Project Context

QN.Expenditure is a cryptocurrency expenditure tracking application with:
- **Backend**: .NET 8.0 with Clean Architecture (CQRS, MediatR, FluentValidation)
- **Frontend**: React + TypeScript + Material-UI + Vite
- **Database**: SQLite with Entity Framework Core

## Git Workflow

Never run `git commit` or `git push` (or any command that commits or pushes to a remote). Stage changes with `git add` and show the diff, then stop — the user handles all commits and pushes.

## Communication Style

When suggesting, reviewing, or explaining anything — approach it as a **senior software engineer**: be opinionated, pragmatic, and focused on correctness and long-term maintainability. Avoid wishy-washy suggestions. If there is a clearly better approach, say so directly and explain why.

## Key Principles

### React Component Development

#### 1. Inline Handlers Preference
**Prefer inline handlers over useCallback** for most cases, especially with Material-UI components which are already optimized.

```typescript
// ✅ Preferred: Inline handler
<Select onChange={(e) => {
  navigate(`/path/${e.target.value}`);
  setPage(0);
}}>

// ❌ Avoid: Unnecessary useCallback
const handleChange = useCallback((e) => {
  navigate(`/path/${e.target.value}`);
}, [navigate])
<Select onChange={handleChange}>
```

**Only use useCallback when:**
- Passing to memoized child components (`React.memo()`)
- Used as dependencies in `useEffect`
- Profiling shows actual performance issues
- Working with large lists (hundreds/thousands of items)

#### 2. Extract Repetitive JSX
When you see duplicate JSX blocks (especially 50+ lines), extract them into reusable components.

```typescript
// ✅ Good: Extracted component
<StatisticsCard type="BUY" stats={formattedStats.buy} />
<StatisticsCard type="SELL" stats={formattedStats.sell} />

// ❌ Bad: 100+ lines of duplicated JSX for BUY/SELL cards
```

#### 3. Consistent Case Normalization
When normalizing string comparisons, **use toUpperCase() consistently** for both display and comparison.

```typescript
// ✅ Correct: Consistent uppercase
<Chip
  label={trade.side.toUpperCase()}
  color={trade.side.toUpperCase() === 'BUY' ? 'success' : 'error'}
/>

// ❌ Incorrect: Mixed casing
<Chip
  label={trade.side.toUpperCase()}
  color={trade.side.toLowerCase() === 'buy' ? 'success' : 'error'}
/>
```

#### 4. Use Modern JavaScript Methods
- Use `toSorted()` instead of `sort()` to avoid mutations
- Use `Set`/`Map` for O(1) lookups instead of arrays
- Use `useMemo()` for expensive computations

```typescript
// ✅ Good: Immutable sort
const availableSymbols = useMemo(() => {
  if (!syncSettings) return [];
  return syncSettings.map((s) => s.symbol).toSorted();
}, [syncSettings]);

// ❌ Bad: Mutating original array
return syncSettings.map((s) => s.symbol).sort();
```

#### 5. Hoist Constants Outside Components
Extract constants, format options, and static config outside the component to avoid recreation on every render.

```typescript
// ✅ Good: Hoisted constant
const DATE_FORMAT_OPTIONS: Intl.DateTimeFormatOptions = {
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
};

export default function TradeHistory() {
  // Use DATE_FORMAT_OPTIONS here
}
```

### Backend Development

#### 1. Clean Architecture
- Follow Domain → Application → Infrastructure → Presentation layers
- Use CQRS pattern with MediatR
- Commands for writes, Queries for reads

#### 2. Naming Conventions
- **Entities**: `PascalCase` (e.g., `ExchangeSetting`)
- **DTOs**: Suffix with `Dto` (e.g., `ExchangeSettingDto`)
- **Commands**: Suffix with `Command` (e.g., `UpsertExchangeSettingCommand`)
- **Queries**: Suffix with `Query` (e.g., `GetExchangeSettingsQuery`)
- **Handlers**: Suffix with `Handler`
- **Validators**: Suffix with `Validator`
- **Id fields**: Always use `Id`, never `ID` — applies to properties, variables, parameters, and documentation (e.g., `userId`, `entity.Id`, `struct { Id string }`).

#### 3. DateTime Precision in EF Core
- All `DateTime` and `DateTime?` properties **must** be stored with second-level precision using `HasPrecision(0)` → maps to `datetime2(0)` in SQL Server
- This applies to every entity configuration; sub-second precision is never needed in this codebase

```csharp
// ✅ Required for all DateTime columns
builder.Property(x => x.DetectedAt).HasPrecision(0);
builder.Property(x => x.CreatedAt).HasPrecision(0).HasDefaultValueSql("GETUTCDATE()");

// ❌ Never rely on the default datetime2(7) precision
builder.Property(x => x.CreatedAt).HasDefaultValueSql("GETUTCDATE()");
```

#### 4. Modern C# Features
- Use **file-scoped namespaces**: `namespace MyNamespace;`
- Use **primary constructors** for dependency injection (C# 12+)
- Use **record types** for DTOs and Commands/Queries
- Always use **async/await** with `CancellationToken`

```csharp
// ✅ Good: Modern C# patterns
namespace Cex.Application.Trade.Queries;

public record GetTradeHistoryQuery(string Symbol, int Page) : IRequest<TradeHistoryDto>;

public class GetTradeHistoryQueryHandler(
    ICurrentUser currentUser,
    ICexDbContext dbContext)
    : IRequestHandler<GetTradeHistoryQuery, TradeHistoryDto>
{
    public async Task<TradeHistoryDto> Handle(
        GetTradeHistoryQuery request,
        CancellationToken cancellationToken)
    {
        // Implementation
    }
}
```

### API Integration

#### 1. Use Generated Client
- Import from `store/api-client.ts` (NSwag generated)
- **Never modify** auto-generated API client files
- Wrap API calls in custom hooks

#### 2. React Query Patterns
```typescript
// ✅ Good: Custom hook wrapping API client
export function useGetTradeHistories(symbol: string, page: number, pageSize: number) {
  return useQuery({
    queryKey: ['trade-histories', symbol, page, pageSize],
    queryFn: () => tradeClient.getTradeHistories(symbol, page, pageSize),
    enabled: !!symbol,
    staleTime: 30000, // 30 seconds
  });
}
```

#### 3. Handle Loading & Error States
Always show loading indicators and user-friendly error messages.

### Performance Priorities

When optimizing React components, prioritize in this order:

1. **CRITICAL**: Eliminate data fetching waterfalls (use `Promise.all()`)
2. **HIGH**: Extract repetitive JSX into components
3. **MEDIUM**: Use `useMemo()` for expensive computations
4. **LOW**: Use `useCallback()` only when profiling shows issues

### File Organization

#### Frontend Structure
```
features/
└── trade/
    └── trade-history/
        ├── components/       # Reusable components
        │   └── StatisticsCard.tsx
        ├── hooks/            # Custom hooks
        │   ├── use-get-trade-histories.ts
        │   └── use-get-trade-statistics.ts
        ├── index.tsx         # Main component
        └── types.ts          # TypeScript types
```

#### Backend Structure
```
Cex.Application/
└── Signal/
    └── Commands/
        └── FindSignal/                  # one subfolder per feature
            └── FindSignalCommand.cs     # command record + handler class in the same file
```

**Rules:**
- Each command/query lives in its own subfolder named after the feature: `Commands/{FeatureName}/`
- The command `record` and its handler `class` are colocated in a single file: `{FeatureName}Command.cs`
- Validators, if present, go in the same subfolder: `{FeatureName}CommandValidator.cs`
- Feature documentation lives inside the feature subfolder, named in `SCREAMING_SNAKE_CASE` after the folder: `{FeatureName}/{FEATURE_NAME}.md` (e.g. `FindSignal/FIND_SIGNAL.md`, `CheckSignalStopLoss/CHECK_SIGNAL_STOP_LOSS.md`)

## Specs and Tickets

Specs and their tickets live under `issues/`, one numbered folder per spec:

```
issues/
└── 002-storybook/                # NNN-slug: three-digit number, in creation order
    ├── SPEC.md                   # the spec (problem, solution, user stories, decisions, vertical slices)
    └── tickets/
        ├── 01-runtime-upgrade/   # NN-slug: two-digit number, in dependency order
        │   ├── TICKET.md
        │   ├── TEST_PLAN.md      # added when the ticket is worked
        │   └── TEST_RESULTS.md   # added when the test plan is run
        └── 02-storybook-tracer-bullet/
            └── TICKET.md
```

**Rules:**
- A new spec takes the next free number in `issues/` and gets its own folder with `SPEC.md` inside.
- Each ticket gets its own folder with `TICKET.md` inside. Do not write tickets as flat files, even when a skill (`to-tickets`, `prd-to-issues`, `write-a-prd`) defaults to that.
- A ticket's test plan and results go in its folder as `TEST_PLAN.md` and `TEST_RESULTS.md`, with no number suffix. A test plan may be drafted ahead of the work, marked **Draft**, and must be reviewed and updated at the start of its ticket. Results are created when the plan is run.
- Checks shared by every ticket in a spec go in one spec-level `TEST_STANDARDS.md`, referenced by ID from each ticket's plan.
- Documents that cover the whole spec, such as an end-to-end regression plan, stay next to `SPEC.md`.
- Tickets link to their spec as `../../SPEC.md`.

## Local Test Environment

For any frontend test that needs the WebAPI (test plans, manual checks, reproducing a bug), use the local stack described in [scripts/test-env/README.md](scripts/test-env/README.md). The maintainer and agents use the same compose files.

- `credentials/qex/docker-compose.local.yml` runs the WebAPI and UI from this checkout against a throwaway SQL Server (`qex-test-mssql`), never the real database.
- `scripts/test-env/up.zsh` starts the stack if needed, migrates the test databases, verifies the WebAPI is using them, and adds the test user and sample data. `down.zsh --purge` resets everything.
- Inside this environment, agents may create, change and delete any data. Never test against the real database or with the maintainer's real login.
- Browser testing uses the frontend dev server on port 5174 against `http://localhost:54321`, because Chrome does not trust the stack's self-signed certificates.

## Code Review Checklist

When reviewing or writing code, check:

### React Components
- [ ] Are inline handlers used instead of unnecessary `useCallback`?
- [ ] Are repetitive JSX blocks extracted into components?
- [ ] Are expensive computations wrapped in `useMemo()`?
- [ ] Are constants hoisted outside the component?
- [ ] Is string comparison case-normalized consistently?
- [ ] Are custom hooks used for API calls?
- [ ] Are loading and error states handled?

### Backend Code
- [ ] Does it follow Clean Architecture layers?
- [ ] Are Commands/Queries using MediatR?
- [ ] Are validators using FluentValidation?
- [ ] Are modern C# features used (file-scoped namespace, primary constructors, records)?
- [ ] Is `CancellationToken` passed through async methods?
- [ ] Are entities properly configured in EF Core?
- [ ] Do all `DateTime`/`DateTime?` columns use `HasPrecision(0)` in their EF Core configuration?

## Common Patterns

### Creating a New React Feature

1. Create feature folder: `src/features/[module]/[feature-name]/`
2. Create custom hooks in `hooks/` directory
3. Create reusable components in `components/` directory
4. Extract repetitive JSX into components
5. Hoist constants outside the main component
6. Use inline handlers for simple event handling
7. Use `useMemo()` for expensive computations

### Creating a New Backend Feature

1. Define entity in Domain layer
2. Create EF Core configuration in Infrastructure layer
3. Create DTO, Command/Query, Handler, and Validator in Application layer
4. Create controller endpoint in WebAPI
5. Regenerate TypeScript API client: `npm run generate-api-client`

### Go Development

#### Naming Conventions
- **Id fields**: Always use `Id`, never `ID` — applies to Go struct fields, parameters, variables, and documentation (e.g., `struct { Id string }`, `CandidateId`, `RiskContextId`, not `CandidateID`, `RiskContextID`).

```go
// ✅ Correct
type RiskDecision struct {
    Id            string
    CandidateId   string
    RiskContextId string
}

// ❌ Incorrect
type RiskDecision struct {
    ID            string
    CandidateID   string
    RiskContextID string
}
```

### Creating a New Go Service (goauthapi, go-auth-bot, etc.)

Every Go service that calls `OpenPostgres` (`golang/shared/database/postgres.go`) draws from the shared Postgres connection budget:

```
Postgres max_connections = number_of_services × SetMaxOpenConns + headroom
```

Current values: `SetMaxOpenConns=25` per service, `max_connections=200` in docker-compose.

**When adding a new Go service:**
1. Count total services that call `OpenPostgres` (currently: `goauthapi`, `go-auth-bot`, `go-email-consumer`, `go-email-worker`, `go-trading-bot`, `go-trading-api`)
2. Verify: `new_total × 25 ≤ max_connections - 10` (keep at least 10 for headroom/superuser)
3. If the budget is exceeded, raise `max_connections` in `credentials/qex/docker-compose.yml` under `qex.postgres → command: postgres -c max_connections=N`
4. Update the comment in that file with the new service count

## Diagrams in Docs

- **Mermaid** for flow, sequence, context and pipeline diagrams in docs people read on GitHub (specs, READMEs): GitHub renders it natively.
- **PlantUML** for class and data-model diagrams where layout precision matters more than GitHub rendering.
- In CLAUDE.md files read mainly by agents and in terminals, plain-text diagrams are fine.

## Anti-Patterns to Avoid

### React
- ❌ Using `useCallback` everywhere "just in case"
- ❌ Using `toLowerCase()` in one place and `toUpperCase()` in another for same data
- ❌ Duplicating large JSX blocks instead of extracting components
- ❌ Creating constants inside component functions
- ❌ Using `sort()` instead of `toSorted()` (causes mutations)
- ❌ Using `.includes()` on arrays for repeated lookups (use `Set` instead)

### Backend
- ❌ Putting business logic in controllers
- ❌ Using non-nullable reference types without enabling nullable context
- ❌ Not passing `CancellationToken` through async methods
- ❌ Using `.sort()` instead of `.OrderBy()` in LINQ queries
- ❌ Not validating commands with FluentValidation

## Quick Reference

**React Hooks Import Priority:**
1. `useState`, `useEffect`, `useMemo` (standard hooks)
2. Third-party hooks (`useQuery`, `useNavigate`)
3. Custom hooks (`useGetTradeHistories`)

**When to use `useCallback`:**
- Child component wrapped in `React.memo()`
- Dependency in `useEffect` or other hooks
- Profiling shows performance issue
- Otherwise: use inline handlers

**Performance Optimization Priority:**
1. Fix data fetching waterfalls
2. Extract repetitive components
3. Memoize expensive computations
4. Only then consider callback memoization

---

For complete coding standards and detailed examples, refer to [.github/copilot-instructions.md](.github/copilot-instructions.md).
