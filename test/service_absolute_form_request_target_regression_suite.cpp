//System Includes
#include <memory>
#include <string>
#include <thread>
#include <chrono>
#include <future>
#include <cstdint>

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

static string send_request_and_read_response( const string& port, const string& raw_request )
{
    io_context io;
    tcp::socket socket( io );
    tcp::resolver resolver( io );
    connect( socket, resolver.resolve( "localhost", port ) );

    socket.write_some( asio::buffer( raw_request.data( ), raw_request.size( ) ) );

    string response;
    response.resize( 4096 );
    std::error_code ec;
    auto bytes = socket.read_some( asio::buffer( response.data( ), response.size( ) ), ec );
    socket.close( );

    if ( ec )
    {
        return "";
    }

    response.resize( bytes );
    return response;
}

void get_method_handler( const shared_ptr< Session > session )
{
    session->close( OK, "OK\n", { { "Content-Length", "3" }, { "Connection", "close" } } );
}

TEST_CASE( "absolute-form request-target is handled correctly", "[service]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "orders" );
    resource->set_method_handler( "GET", get_method_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->publish( resource );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );

    thread worker( [ service, settings ]
    {
        service->start( settings );
    } );

    const auto port = to_string( bound_port.get_future( ).get( ) );

    SECTION( "origin-form request-target" )
    {
        const string request = "GET /orders?status=open HTTP/1.1\r\nHost: localhost\r\n\r\n";
        const auto response = send_request_and_read_response( port, request );
        REQUIRE( response.find( "200 OK" ) != string::npos );
    }

    SECTION( "absolute-form request-target" )
    {
        const string request = "GET http://service.local/orders?status=open HTTP/1.1\r\nHost: service.local\r\n\r\n";
        const auto response = send_request_and_read_response( port, request );
        REQUIRE( response.find( "200 OK" ) != string::npos );
    }

    SECTION( "absolute-form with explicit port" )
    {
        const string request = "GET http://service.local:8080/orders HTTP/1.1\r\nHost: service.local:8080\r\n\r\n";
        const auto response = send_request_and_read_response( port, request );
        REQUIRE( response.find( "200 OK" ) != string::npos );
    }

    service->stop( );
    worker.join( );
}

int main( int argc, char* argv[] )
{
    return Catch::Session( ).run( argc, argv );
}
