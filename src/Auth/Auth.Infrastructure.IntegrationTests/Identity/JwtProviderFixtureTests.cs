using System.IdentityModel.Tokens.Jwt;
using Auth.Application.Account.DTOs;
using Auth.Infrastructure.Identity;
using Microsoft.Extensions.Options;
using Shouldly;

namespace Auth.Infrastructure.IntegrationTests.Identity;

/// <summary>
/// Writes access tokens produced by the real JwtProvider as fixtures for the Go
/// trading_api tests, so claim names, issuer and audience cannot silently drift
/// between the issuer (.NET) and the validator (Go). The settings must match
/// testJwt in golang/trading_api/cmd/controller_tests/main_test.go.
/// </summary>
public class JwtProviderFixtureTests
{
    private const string FixtureUserId = "dotnet-fixture-user";

    private static readonly JwtConfig TestJwt = new()
    {
        Issuer = "qex-test-issuer",
        Audience = "qex-test-audience",
        AccessTokenSecretKey = "qex-test-access-token-secret-at-least-32-bytes",
        RefreshTokenSecretKey = "qex-test-refresh-token-secret-at-least-32-bytes"
    };

    [Theory]
    [InlineData(true, "dotnet_confirmed.jwt", TokenType.Login)]
    [InlineData(false, "dotnet_unconfirmed.jwt", TokenType.NeedActivate)]
    public void GenerateTokens_WritesTradingApiFixture(bool emailConfirmed, string fileName, string expectedType)
    {
        var provider = new JwtProvider(Options.Create(TestJwt));
        var user = new UserProfileDto
        {
            Id = FixtureUserId,
            Email = "fixture@example.com",
            FirstName = "Fixture",
            LastName = "User",
            EmailConfirmed = emailConfirmed
        };

        var (accessToken, _, _, _) = provider.GenerateTokens(user, rememberMe: false);

        var token = new JwtSecurityTokenHandler().ReadJwtToken(accessToken);
        token.Claims.Single(c => c.Type == "id").Value.ShouldBe(FixtureUserId);
        token.Claims.Single(c => c.Type == "type").Value.ShouldBe(expectedType);

        File.WriteAllText(Path.Combine(FixtureDirectory(), fileName), accessToken + "\n");
    }

    private static string FixtureDirectory()
    {
        for (var dir = new DirectoryInfo(AppContext.BaseDirectory); dir != null; dir = dir.Parent)
        {
            var candidate = Path.Combine(dir.FullName, "golang", "trading_api", "cmd", "controller_tests", "testdata");
            if (Directory.Exists(Path.Combine(dir.FullName, "golang", "trading_api")))
            {
                Directory.CreateDirectory(candidate);
                return candidate;
            }
        }

        throw new DirectoryNotFoundException("golang/trading_api not found above " + AppContext.BaseDirectory);
    }
}
