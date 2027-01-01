-- Sample data for the test user. Run by up.zsh against the test databases only.
-- Safe to run more than once: it does nothing if the test user already has data.
SET NOCOUNT ON;
DECLARE @u nvarchar(450) = (SELECT Id FROM QexAuthTest.dbo.Users WHERE Email = '$(TEST_USER_EMAIL)');
IF @u IS NULL
BEGIN
  RAISERROR('Test user not found in QexAuthTest.', 16, 1);
  RETURN;
END;

USE QexCexTest;
IF EXISTS (SELECT 1 FROM ExchangeSettings WHERE UserId = @u)
BEGIN
  PRINT 'Seed data already present, skipping.';
  RETURN;
END;

-- Fake keys only: nothing here can authenticate against a real exchange.
INSERT INTO ExchangeSettings (UserId, ExchangeName, ApiKey, Secret, Passphrase)
VALUES (@u, 'KuCoin', 'fake-api-key', 'fake-secret', 'fake-pass');
INSERT INTO BnbSettings (UserId, ApiKey, SecretKey) VALUES (@u, 'fake-bnb-key', 'fake-bnb-secret');

INSERT INTO SyncSettings (UserId, Symbol, StartSync, LastSync)
VALUES (@u, 'BTC-USDT', '2026-12-01', '2026-12-30'), (@u, 'ETH-USDT', '2026-12-01', '2026-12-30');

INSERT INTO SpotOrderSyncSettings (UserId, Symbol, LastSyncAt)
VALUES (@u, 'BTCUSDT', '2026-12-30T10:00:00'), (@u, 'ETHUSDT', '2026-12-29T08:30:00');

;WITH n AS (SELECT TOP (25) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS i FROM sys.all_objects)
INSERT INTO TradeHistories (UserId, TradeId, Symbol, OrderId, CounterOrderId, Side, Liquidity, ForceTaker,
  Price, Size, Funds, Fee, FeeRate, FeeCurrency, Stop, TradeType, Type, TradedAt)
SELECT @u, 900000 + i, 'BTC-USDT', CONCAT('ord-', i), CONCAT('cnt-', i),
  CASE WHEN i % 2 = 0 THEN 'buy' ELSE 'sell' END, 'taker', 0,
  95000 + i * 37.5, 0.001 * i, (95000 + i * 37.5) * 0.001 * i, 0.1, 0.001, 'USDT', '', 'TRADE', 'limit',
  DATEADD(HOUR, -i, '2026-12-31T12:00:00')
FROM n;

-- Signals are not per user.
IF NOT EXISTS (SELECT 1 FROM Signals)
BEGIN
  ;WITH n AS (SELECT TOP (30) ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS i FROM sys.all_objects)
  INSERT INTO Signals (Symbol, Interval, SignalType, DetectedAt, PreviousCandleAt, RsiValue, PreviousRsiValue,
    EntryPrice, StopLoss, TakeProfit, Leverage, MaxProfit, EntryHitAt, StopLossHitAt, TakeProfitHitAt,
    EntryHitAfterMinutes, MaxProfitHitAfterMinutes, StopLossHitAfterMinutes)
  SELECT CASE i % 3 WHEN 0 THEN 'BTCUSDT' WHEN 1 THEN 'ETHUSDT' ELSE 'SOLUSDT' END, '5m',
    CASE WHEN i % 2 = 0 THEN 'Long' ELSE 'Short' END,
    DATEADD(MINUTE, -i * 45, '2026-12-31T12:00:00'), DATEADD(MINUTE, -i * 45 - 5, '2026-12-31T12:00:00'),
    25 + i, 30 + i, 100 + i, 95 + i, 110 + i, 10, i * 0.35,
    CASE WHEN i % 4 = 0 THEN NULL ELSE DATEADD(MINUTE, -i * 45 + 10, '2026-12-31T12:00:00') END,
    CASE WHEN i % 5 = 0 THEN DATEADD(MINUTE, -i * 45 + 60, '2026-12-31T12:00:00') END,
    CASE WHEN i % 7 = 0 THEN DATEADD(MINUTE, -i * 45 + 90, '2026-12-31T12:00:00') END,
    CASE WHEN i % 4 = 0 THEN -1 ELSE 10 END, i * 3, CASE WHEN i % 5 = 0 THEN 60 ELSE -1 END
  FROM n;
END;

-- Status 4 is PAUSED, so no bot logic acts on the grid.
INSERT INTO SpotGrids (UserId, Symbol, LowerPrice, UpperPrice, TriggerPrice, NumberOfGrids, GridMode, Investment,
  BaseBalance, QuoteBalance, Profit, TakeProfit, StopLoss, Status, CreatedAt, UpdatedAt)
VALUES (@u, 'BTCUSDT', 90000, 100000, 95000, 5, 0, 1000, 0, 1000, 12.5, 105000, 85000, 4, '2026-12-20', '2026-12-30');
DECLARE @g bigint = SCOPE_IDENTITY();
INSERT INTO SpotGridSteps (SpotGridId, BuyPrice, SellPrice, Qty, OrderId, Status, Type)
VALUES (@g, 90000, 92000, 0.002, NULL, 'AwaitingBuy', 'Normal'),
       (@g, 92000, 94000, 0.002, NULL, 'AwaitingBuy', 'Normal'),
       (@g, 94000, 96000, 0.002, NULL, 'AwaitingBuy', 'Normal');

PRINT 'Seed data inserted.';
