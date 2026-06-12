//System Includes
#include <chrono>
#include <thread>
#include <future>
#include <string>
#include <istream>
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
using std::string;
using std::thread;
using std::istream;
using std::getline;
using std::promise;
using std::function;
using std::to_string;
using std::shared_ptr;
using std::make_shared;
using std::chrono::seconds;
using std::future_status;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::connect;
using asio::streambuf;
using asio::io_context;
using asio::ip::tcp;

//A server-wide OPTIONS request uses the asterisk-form request-target ("*", RFC
//9110 section 7.1). The authentication handler runs immediately after the
//request line is parsed and before routing, so it observes the parsed target
//for every request -- including one that matches no published resource.
TEST_CASE( "OPTIONS asterisk-form request-target is parsed verbatim", "[service]" )
{
    promise< string > captured_method;
    promise< string > captured_path;

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    promise< uint16_t > bound_port;

    auto service = make_shared< Service >( );
    service->set_ready_handler( [ &bound_port ]( Service & service )
    {
        bound_port.set_value( service.get_http_uri( )->get_port( ) );
    } );
    service->set_authentication_handler( [ &captured_method, &captured_path ]
        ( const shared_ptr< Session > session, const function< void ( const shared_ptr< Session > ) >& )
    {
        const auto request = session->get_request( );
        captured_method.set_value( request->get_method( ) );
        captured_path.set_value( request->get_path( ) );
        session->close( 200, "", { { "Content-Length", "0" } } );
    } );

    thread service_thread( [ service, settings ]( )
    {
        try
        {
            service->start( settings );
        }
        catch ( ... ) { }
    } );

    const auto port = to_string( bound_port.get_future( ).get( ) );

    io_context io;
    tcp::socket socket( io );
    tcp::resolver resolver( io );
    connect( socket, resolver.resolve( "localhost", port ) );

    const string request = "OPTIONS * HTTP/1.1\r\nHost: localhost\r\n\r\n";
    asio::write( socket, asio::buffer( request ) );

    auto method_future = captured_method.get_future( );
    auto path_future = captured_path.get_future( );

    REQUIRE( method_future.wait_for( seconds( 5 ) ) == future_status::ready );
    REQUIRE( path_future.wait_for( seconds( 5 ) ) == future_status::ready );
    REQUIRE( method_future.get( ) == "OPTIONS" );
    REQUIRE( path_future.get( ) == "*" );

    socket.close( );
    service->stop( );
    service_thread.join( );
}

//A named OPTIONS request must continue to resolve to its resource handler; the
//asterisk-form handling must not regress ordinary path routing.
TEST_CASE( "named OPTIONS request still routes to its resource handler", "[service]" )
{
    promise< string > handler_path;

    auto resource = make_shared< Resource >( );
    resource->set_path( "/resource" );
    resource->set_method_handler( "OPTIONS", [ &handler_path ]( const shared_ptr< Session > session )
    {
        handler_path.set_value( session->get_request( )->get_path( ) );
        session->close( 204, "", { { "Content-Length", "0" } } );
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

    thread service_thread( [ service, settings ]( )
    {
        try
        {
            service->start( settings );
        }
        catch ( ... ) { }
    } );

    const auto port = to_string( bound_port.get_future( ).get( ) );

    io_context io;
    tcp::socket socket( io );
    tcp::resolver resolver( io );
    connect( socket, resolver.resolve( "localhost", port ) );

    const string request = "OPTIONS /resource HTTP/1.1\r\nHost: localhost\r\n\r\n";
    asio::write( socket, asio::buffer( request ) );

    streambuf response;
    asio::read_until( socket, response, "\r\n" );
    istream response_stream( &response );
    string status_line;
    getline( response_stream, status_line );

    auto path_future = handler_path.get_future( );
    REQUIRE( path_future.wait_for( seconds( 5 ) ) == future_status::ready );
    REQUIRE( path_future.get( ) == "/resource" );
    REQUIRE( status_line.find( "204" ) != string::npos );

    socket.close( );
    service->stop( );
    service_thread.join( );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
