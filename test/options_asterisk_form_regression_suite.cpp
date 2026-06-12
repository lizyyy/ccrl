//System Includes
#include <thread>
#include <future>
#include <string>
#include <cstdint>
#include <memory>
#include <functional>
#include <sstream>

//Project Includes
#include <restbed>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::thread;
using std::promise;
using std::to_string;
using std::shared_ptr;
using std::make_shared;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;
using asio::streambuf;

void worker( shared_ptr< Service > service, shared_ptr< Settings > settings )
{
    service->start( settings );
}

string send_request_and_read_status_line( uint16_t port, const string& request )
{
    io_context io;
    tcp::socket socket( io );
    tcp::resolver resolver( io );
    connect( socket, resolver.resolve( "localhost", to_string( port ) ) );

    asio::write( socket, asio::buffer( request ) );

    streambuf response;
    asio::read_until( socket, response, "\r\n" );

    socket.close( );

    std::istream response_stream( &response );
    string status_line;
    std::getline( response_stream, status_line );

    return status_line;
}

TEST_CASE( "OPTIONS * HTTP/1.1 with registered asterisk handler returns 200", "[service][options]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "*" );
    resource->set_method_handler( "OPTIONS", []( const shared_ptr< Session > session )
    {
        session->close( 200, "", { { "Allow", "OPTIONS" } } );
    } );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->publish( resource );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );

    thread restbed_thread( worker, service, settings );

    const auto port = bound_port.get_future( ).get( );

    const auto status_line = send_request_and_read_status_line(
        port, "OPTIONS * HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n" );

    service->stop( );
    restbed_thread.join( );

    REQUIRE( status_line.find( "200" ) != string::npos );
}

TEST_CASE( "OPTIONS /test HTTP/1.1 with registered path handler returns 200", "[service][options]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "test" );
    resource->set_method_handler( "OPTIONS", []( const shared_ptr< Session > session )
    {
        session->close( 200, "", { { "Allow", "OPTIONS" } } );
    } );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->publish( resource );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );

    thread restbed_thread( worker, service, settings );

    const auto port = bound_port.get_future( ).get( );

    const auto status_line = send_request_and_read_status_line(
        port, "OPTIONS /test HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n" );

    service->stop( );
    restbed_thread.join( );

    REQUIRE( status_line.find( "200" ) != string::npos );
}

TEST_CASE( "OPTIONS * HTTP/1.1 without asterisk handler returns 404 not 500", "[service][options]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "test" );
    resource->set_method_handler( "GET", []( const shared_ptr< Session > session )
    {
        session->close( 200 );
    } );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->publish( resource );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );

    thread restbed_thread( worker, service, settings );

    const auto port = bound_port.get_future( ).get( );

    const auto status_line = send_request_and_read_status_line(
        port, "OPTIONS * HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n" );

    service->stop( );
    restbed_thread.join( );

    // Must NOT be a 500 Internal Server Error (the bug we're fixing).
    REQUIRE( status_line.find( "500" ) == string::npos );
    // Should be 404 Not Found — no resource registered for "*".
    REQUIRE( status_line.find( "404" ) != string::npos );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
