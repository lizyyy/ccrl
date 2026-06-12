#include "client.h"
#include "include/utils.h"
#include "server.h"
#include "smartdns/dns.h"
#include "smartdns/util.h"
#include "gtest/gtest.h"
#include <fstream>
#include <map>
#include <sstream>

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

TEST_F(DDR, DDR_PRIORITY)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	server_upstream.Start("udp://0.0.0.0:61053",
						  [&](struct smartdns::ServerRequestContext *request) { return smartdns::SERVER_REQUEST_SOA; });

	/* Multiple DDR-enabled listeners, each with an explicit -ddr-priority. */
	server.Start(R"""(bind [::]:60053 -ddr
bind-tls [::]:60153 -ddr -ddr-priority 20
bind-https [::]:60253 -ddr -ddr-priority 10 -alpn h2
server 127.0.0.1:61053
log-console yes
log-level debug
cache-persist no)""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("_dns.resolver.arpa SVCB", 60053));
	std::cout << client.GetResult() << std::endl;
	ASSERT_EQ(client.GetAnswerNum(), 2);
	EXPECT_EQ(client.GetStatus(), "NOERROR");

	/* The SvcPriority is the first token of the SVCB rdata. Map it per ALPN. */
	std::map<std::string, int> alpn_priority;
	for (auto &ans : client.GetAnswer()) {
		EXPECT_EQ(ans.GetName(), "_dns.resolver.arpa");
		EXPECT_EQ(ans.GetType(), "SVCB");

		std::istringstream iss(ans.GetData());
		int priority = 0;
		iss >> priority;

		if (ans.GetData().find("alpn=\"h2\"") != std::string::npos) {
			alpn_priority["h2"] = priority;
		}
		if (ans.GetData().find("alpn=\"dot\"") != std::string::npos) {
			alpn_priority["dot"] = priority;
		}
	}

	/* DoH (priority 10) must be preferred over DoT (priority 20). */
	ASSERT_TRUE(alpn_priority.find("h2") != alpn_priority.end());
	ASSERT_TRUE(alpn_priority.find("dot") != alpn_priority.end());
	EXPECT_EQ(alpn_priority["h2"], 10);
	EXPECT_EQ(alpn_priority["dot"], 20);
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
