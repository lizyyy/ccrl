//System Includes
#include <map>
#include <thread>
#include <future>
#include <string>
#include <cstdint>
#include <memory>
#include <functional>

//Project Includes
#include <restbed>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::map;
using std::string;
using std::thread;
using std::promise;
using std::multimap;
using std::to_string;
using std::shared_ptr;
using std::make_shared;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;

// Read the full raw HTTP response from the socket (up to EOF or a generous limit).
static string read_response( tcp::socket& socket )
{
    asio::streambuf buf;
    asio::error_code ec;
    asio::read_until( socket, buf, "\r\n\r\n", ec );

    if ( ec )
    {
        return "";
    }

    // Extract headers portion.
    std::istream stream( &buf );
    string raw;
    string line;

    while ( std::getline( stream, line ) )
    {
        raw += line + "\n";

        if ( line == "\r" or line.empty( ) )
        {
            break;
        }
    }

    return raw;
}

static int count_header_occurrences( const string& raw_response, const string& header_name )
{
    int count = 0;
    string lower_response = raw_response;
    string lower_name = header_name;

    for ( auto& c : lower_response )
    {
        c = static_cast< char >( std::tolower( static_cast< unsigned char >( c ) ) );
    }

    for ( auto& c : lower_name )
    {
        c = static_cast< char >( std::tolower( static_cast< unsigned char >( c ) ) );
    }

    string::size_type pos = 0;

    while ( ( pos = lower_response.find( lower_name, pos ) ) != string::npos )
    {
        // Make sure it's at the beginning of a line (header name).
        if ( pos == 0 or lower_response[ pos - 1 ] == '\n' )
        {
            // Verify it's followed by a colon.
            auto colon_pos = lower_response.find( ':', pos + lower_name.size( ) );
            auto newline_pos = lower_response.find( '\n', pos + lower_name.size( ) );

            if ( colon_pos != string::npos and ( newline_pos == string::npos or colon_pos < newline_pos ) )
            {
                count++;
            }
        }

        pos += lower_name.size( );
    }

    return count;
}

void method_handler( const shared_ptr< Session > session )
{
    // Session-level header (priority 3).
    session->set_header( "Content-Type", "text/session" );

    Response response;
    response.set_status_code( 200 );
    response.set_body( "OK" );
    // Response-level headers (priority 4 – should win for single-value headers).
    response.set_header( "Content-Type", "application/json" );
    response.set_header( "Content-Length", "2" );
    response.add_header( "Set-Cookie", "response_cookie=r; Path=/" );

    session->close( response );
}

TEST_CASE( "response headers override lower-priority single-value headers", "[regression]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "test" );
    resource->set_method_handler( "GET", method_handler );
    // Resource-level default headers (priority 2).
    resource->set_default_header( "Content-Type", "text/resource" );
    resource->set_default_header( "Content-Length", "999" );
    resource->set_default_header( "Set-Cookie", "resource_cookie=a; Path=/" );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    // Service-level default headers (priority 1).
    settings->set_default_header( "Content-Type", "text/settings" );
    settings->set_default_header( "Content-Length", "888" );
    settings->set_default_header( "X-Service", "restbed" );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->publish( resource );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );

    thread restbed_thread( [ service, settings ]( )
    {
        service->start( settings );
    } );

    const auto port = to_string( bound_port.get_future( ).get( ) );

    io_context io_context;
    tcp::socket socket( io_context );
    tcp::resolver resolver( io_context );
    connect( socket, resolver.resolve( "localhost", port ) );

    string request = "GET /test HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n";
    socket.write_some( asio::buffer( request.data( ), request.size( ) ) );

    const auto raw_response = read_response( socket );

    service->stop( );
    restbed_thread.join( );

    // Single-value headers must appear exactly once.
    REQUIRE( count_header_occurrences( raw_response, "Content-Type" ) == 1 );
    REQUIRE( count_header_occurrences( raw_response, "Content-Length" ) == 1 );

    // The winning value must be the response-level one.
    REQUIRE( raw_response.find( "Content-Type: application/json" ) != string::npos );
    REQUIRE( raw_response.find( "Content-Length: 2" ) != string::npos );

    // Headers only set at one level should pass through unchanged.
    REQUIRE( count_header_occurrences( raw_response, "X-Service" ) == 1 );
    REQUIRE( raw_response.find( "X-Service: restbed" ) != string::npos );

    // Repeatable headers (Set-Cookie) should accumulate across levels.
    REQUIRE( count_header_occurrences( raw_response, "Set-Cookie" ) == 2 );
    REQUIRE( raw_response.find( "resource_cookie=a" ) != string::npos );
    REQUIRE( raw_response.find( "response_cookie=r" ) != string::npos );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
