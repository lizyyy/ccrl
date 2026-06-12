#include "client.h"
#include "include/utils.h"
#include "server.h"
#include "smartdns/dns.h"
#include "smartdns/util.h"
#include "gtest/gtest.h"
#include <fstream>

class DDR : public ::testing::Test
{
  protected:
	virtual void SetUp() {}
	virtual void TearDown() {}
};

TEST_F(DDR, DDR_RESPONSE)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	server_upstream.Start("udp://0.0.0.0:61053",
						  [&](struct smartdns::ServerRequestContext *request) { return smartdns::SERVER_REQUEST_SOA; });

	server.Start(R"""(bind [::]:60053 -ddr
bind-tls [::]:60153 -ddr
bind-https [::]:60253 -ddr -alpn h2
bind-tcp [::]:60353
server 127.0.0.1:61053
log-console yes
log-level debug
cache-persist no)""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("_dns.resolver.arpa SVCB", 60053));
	std::cout << client.GetResult() << std::endl;
	ASSERT_EQ(client.GetAnswerNum(), 2);
	EXPECT_EQ(client.GetStatus(), "NOERROR");

	bool has_doq = false;
	bool has_dot = false;

	for (auto &ans : client.GetAnswer()) {
		EXPECT_EQ(ans.GetName(), "_dns.resolver.arpa");
		EXPECT_EQ(ans.GetType(), "SVCB");
		if (ans.GetData().find("alpn=\"h2\"") != std::string::npos) {
			has_doq = true;
		}
		if (ans.GetData().find("alpn=\"dot\"") != std::string::npos) {
			has_dot = true;
		}
	}
	EXPECT_TRUE(has_doq);
	EXPECT_TRUE(has_dot);
}

TEST_F(DDR, DDR_SOA)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	server_upstream.Start("udp://0.0.0.0:61053",
						  [&](struct smartdns::ServerRequestContext *request) { return smartdns::SERVER_REQUEST_SOA; });

	server.Start(R"""(bind [::]:60053
bind-tls [::]:60053
server 127.0.0.1:61053
log-console yes
log-level debug
cache-persist no)""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("_dns.resolver.arpa SVCB", 60053));
	std::cout << client.GetResult() << std::endl;
	ASSERT_EQ(client.GetAuthorityNum(), 1);
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	EXPECT_EQ(client.GetAuthority()[0].GetName(), "_dns.resolver.arpa");
	EXPECT_EQ(client.GetAuthority()[0].GetType(), "SOA");
}

TEST_F(DDR, DDR_PRIORITY)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	server_upstream.Start("udp://0.0.0.0:61053",
						  [&](struct smartdns::ServerRequestContext *request) { return smartdns::SERVER_REQUEST_SOA; });

	/* bind-https has explicit priority 10, bind-tls has explicit priority 5,
	 * bind-http has no explicit priority (auto-assigned after max explicit). */
	server.Start(R"""(bind [::]:60053 -ddr
bind-https [::]:60253 -ddr -ddr-priority 10
bind-tls [::]:60153 -ddr -ddr-priority 5
bind-http [::]:60453 -ddr
server 127.0.0.1:61053
log-console yes
log-level debug
cache-persist no)""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("_dns.resolver.arpa SVCB", 60053));
	std::cout << client.GetResult() << std::endl;
	/* Expect 3 SVCB records: TLS(5), HTTPS(10), HTTP(auto=11).
	 * UDP is skipped (no ALPN). */
	ASSERT_EQ(client.GetAnswerNum(), 3);
	EXPECT_EQ(client.GetStatus(), "NOERROR");

	/* dig SVCB data format: "<priority> <target> <params...>"
	 * e.g. "5 . alpn=\"dot\" port=60153" */
	int prio_dot = -1;
	int prio_h2 = -1;
	int prio_http = -1;

	for (auto &ans : client.GetAnswer()) {
		EXPECT_EQ(ans.GetName(), "_dns.resolver.arpa");
		EXPECT_EQ(ans.GetType(), "SVCB");
		std::string data = ans.GetData();
		int prio = std::stoi(data);

		if (data.find("alpn=\"dot\"") != std::string::npos) {
			prio_dot = prio;
		}
		if (data.find("alpn=\"h2,http/1.1\"") != std::string::npos) {
			prio_h2 = prio;
		}
		if (data.find("alpn=\"http/1.1\"") != std::string::npos) {
			prio_http = prio;
		}
	}

	/* Explicit priorities must match config */
	EXPECT_EQ(prio_dot, 5);
	EXPECT_EQ(prio_h2, 10);
	/* Auto priority should be max_explicit(10) + 1 = 11 */
	EXPECT_EQ(prio_http, 11);
}
