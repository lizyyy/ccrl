/*
 * Copyright 2013-2026, Corvusoft Ltd, All Rights Reserved.
 */

//System Includes
#include <string>
#include <cstdint>

//Project Includes
#include <corvusoft/restbed/uri.hpp>
#include <corvusoft/restbed/request.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::uint16_t;

//Project Namespaces
using restbed::Uri;
using restbed::Request;

//External Namespaces

TEST_CASE( "uri is_valid accepts host-only http URL", "[uri]" )
{
    REQUIRE( Uri::is_valid( "http://example.com" ) );
}

TEST_CASE( "uri is_valid accepts host-only https URL", "[uri]" )
{
    REQUIRE( Uri::is_valid( "https://example.com" ) );
}

TEST_CASE( "uri constructor accepts host-only http URL", "[uri]" )
{
    REQUIRE_NOTHROW( Uri( "http://example.com" ) );
}

TEST_CASE( "uri constructor accepts host-only https URL", "[uri]" )
{
    REQUIRE_NOTHROW( Uri( "https://example.com" ) );
}

TEST_CASE( "request from host-only http URI gets default path and port", "[request]" )
{
    const Request request( Uri( "http://example.com" ) );

    REQUIRE( request.get_path( ) == "/" );
    REQUIRE( request.get_port( ) == 80 );
    REQUIRE( request.get_protocol( ) == "HTTP" );
}

TEST_CASE( "request from host-only https URI gets default path and port", "[request]" )
{
    const Request request( Uri( "https://example.com" ) );

    REQUIRE( request.get_path( ) == "/" );
    REQUIRE( request.get_port( ) == 443 );
    REQUIRE( request.get_protocol( ) == "HTTPS" );
}

TEST_CASE( "uri is_valid still accepts full URL with path", "[uri]" )
{
    REQUIRE( Uri::is_valid( "http://example.com/resource" ) );
    REQUIRE( Uri::is_valid( "https://example.com:8080/path?q=1#frag" ) );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
