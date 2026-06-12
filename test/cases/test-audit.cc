/*************************************************************************
 *
 * Copyright (C) 2018-2025 Ruilin Peng (Nick) <pymumu@gmail.com>.
 *
 * smartdns is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * smartdns is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>.
 */

#include "client.h"
#include "include/utils.h"
#include "server.h"
#include "smartdns/dns.h"
#include "gtest/gtest.h"
#include <fstream>
#include <regex>
#include <string>

class Audit : public ::testing::Test
{
  protected:
	virtual void SetUp() {}
	virtual void TearDown() {}
};

TEST_F(Audit, log)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	Defer
	{
		unlink("/tmp/audit.log");
	};

	server_upstream.Start("udp://0.0.0.0:61053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype != DNS_T_A) {
			return smartdns::SERVER_REQUEST_SOA;
		}

		smartdns::MockServer::AddIP(request, request->domain.c_str(), "1.2.3.4", 611);
		return smartdns::SERVER_REQUEST_OK;
	});

	server.Start(R"""(bind [::]:60053
 audit-file /tmp/audit.log
 audit-enable yes
 server 127.0.0.1:61053
 )""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("a.com", 60053));
	std::cout << client.GetResult() << std::endl;
	ASSERT_EQ(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	EXPECT_EQ(client.GetAnswer()[0].GetName(), "a.com");
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");

	std::ifstream audit_file("/tmp/audit.log");
	std::string line;
	bool found = false;
	while (std::getline(audit_file, line)) {
		if (line.find("a.com") != std::string::npos) {
			found = true;
			break;
		}
	}

	audit_file.close();

	ASSERT_TRUE(found) << "Audit log for a.com not found";
}

/* Helper: extract a JSON string value for a given key. Returns empty string if not found. */
static std::string _json_get_string(const std::string &json, const std::string &key)
{
	std::regex re("\"" + key + "\"\\s*:\\s*\"([^\"]*)\"");
	std::smatch m;
	if (std::regex_search(json, m, re)) {
		return m[1].str();
	}
	return "";
}

/* Helper: extract a JSON number/boolean/raw value for a given key. Returns empty string if not found. */
static std::string _json_get_raw(const std::string &json, const std::string &key)
{
	std::regex re("\"" + key + "\"\\s*:\\s*([^,}\\s]+)");
	std::smatch m;
	if (std::regex_search(json, m, re)) {
		return m[1].str();
	}
	return "";
}

TEST_F(Audit, log_json)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	Defer
	{
		unlink("/tmp/audit-json.log");
	};

	server_upstream.Start("udp://0.0.0.0:61053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype != DNS_T_A) {
			return smartdns::SERVER_REQUEST_SOA;
		}

		smartdns::MockServer::AddIP(request, request->domain.c_str(), "1.2.3.4", 611);
		return smartdns::SERVER_REQUEST_OK;
	});

	server.Start(R"""(bind [::]:60053
 audit-file /tmp/audit-json.log
 audit-enable yes
 audit-format json
 server 127.0.0.1:61053
 )""");
	smartdns::Client client;
	ASSERT_TRUE(client.Query("a.com", 60053));
	std::cout << client.GetResult() << std::endl;
	ASSERT_EQ(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	EXPECT_EQ(client.GetAnswer()[0].GetName(), "a.com");
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");

	std::ifstream audit_file("/tmp/audit-json.log");
	std::string line;
	bool found = false;
	while (std::getline(audit_file, line)) {
		if (line.find("\"a.com\"") != std::string::npos) {
			found = true;
			break;
		}
	}
	audit_file.close();

	ASSERT_TRUE(found) << "JSON audit log for a.com not found";

	/* Validate basic JSON structure */
	EXPECT_EQ(line.front(), '{') << "Line should start with '{': " << line;
	EXPECT_EQ(line.back(), '}') << "Line should end with '}': " << line;

	/* Validate required fields */
	EXPECT_EQ(_json_get_string(line, "domain"), "a.com");
	EXPECT_FALSE(_json_get_string(line, "client").empty()) << "client field should not be empty";
	EXPECT_FALSE(_json_get_string(line, "timestamp").empty()) << "timestamp field should not be empty";
	EXPECT_FALSE(_json_get_string(line, "group").empty()) << "group field should not be empty";

	/* qtype for A record = 1 */
	EXPECT_EQ(_json_get_raw(line, "qtype"), "1");

	/* query_time and speed_time should be numeric */
	EXPECT_FALSE(_json_get_raw(line, "query_time").empty()) << "query_time should be present";
	EXPECT_FALSE(_json_get_raw(line, "speed_time").empty()) << "speed_time should be present";

	/* results should be a JSON array containing "1.2.3.4" */
	std::regex results_re("\"results\"\\s*:\\s*\\[([^\\]]*)\\]");
	std::smatch results_match;
	ASSERT_TRUE(std::regex_search(line, results_match, results_re)) << "results array not found in: " << line;
	EXPECT_NE(results_match[1].str().find("1.2.3.4"), std::string::npos)
		<< "results should contain 1.2.3.4, got: [" << results_match[1].str() << "]";

	/* has_soa should be a boolean */
	std::string has_soa = _json_get_raw(line, "has_soa");
	EXPECT_TRUE(has_soa == "true" || has_soa == "false") << "has_soa should be true or false, got: " << has_soa;
}
