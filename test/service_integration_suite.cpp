//System Includes
#include <atomic>
#include <memory>
#include <string>
#include <thread>
#include <stdexcept>

//Project Includes
#include <corvusoft/restbed/uri.hpp>
#include <corvusoft/restbed/service.hpp>
#include <corvusoft/restbed/session.hpp>
#include <corvusoft/restbed/resource.hpp>
#include <corvusoft/restbed/settings.hpp>
#include <corvusoft/restbed/ssl_settings.hpp>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::atomic;
using std::string;
using std::thread;
using std::exception;
using std::to_string;
using std::shared_ptr;
using std::make_shared;
using std::runtime_error;

//Project Namespaces
using restbed::Service;
using restbed::Session;
using restbed::Settings;
using restbed::Resource;
using restbed::SSLSettings;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;

namespace
{
    struct ParseResult
    {
        int error_status = -1;
        bool handler_called = false;
        string response = "";
    };
    
    //Spins up a service exposing a single resource with GET and a custom method
    //handler, sends the supplied raw request bytes over a real socket, and
    //records whether a method handler ran or the error handler fired, plus the
    //raw response. The error handler captures the status code that parsing
    //resolved to (e.g. 400 for malformed requests).
    ParseResult send_raw_request( const string& raw )
    {
        atomic< int > error_status { -1 };
        atomic< bool > handler_called { false };
        ParseResult result;
        
        auto resource = make_shared< Resource >( );
        resource->set_path( "/resource" );
        
        const auto method_handler = [ &handler_called ]( const shared_ptr< Session > session )
        {
            handler_called = true;
            const string body = "OK";
            session->close( 200, body, { { "Content-Length", to_string( body.size( ) ) }, { "Connection", "close" } } );
        };
        resource->set_method_handler( "GET", method_handler );
        resource->set_method_handler( "CUSTOM", method_handler );
        
        auto settings = make_shared< Settings >( );
        settings->set_port( 0 );
        
        shared_ptr< thread > worker = nullptr;
        
        Service service;
        service.publish( resource );
        service.set_error_handler( [ &error_status ]( const int status, const exception&, const shared_ptr< Session > session )
        {
            error_status = status;
            
            if ( session not_eq nullptr and session->is_open( ) )
            {
                const string body = "error";
                session->close( status, body, { { "Content-Length", to_string( body.size( ) ) }, { "Connection", "close" } } );
            }
        } );
        service.set_ready_handler( [ &worker, &raw, &result ]( Service & service )
        {
            const auto port = to_string( service.get_http_uri( )->get_port( ) );
            
            worker = make_shared< thread >( [ &service, port, &raw, &result ]( )
            {
                try
                {
                    io_context io;
                    tcp::socket socket( io );
                    tcp::resolver resolver( io );
                    connect( socket, resolver.resolve( "localhost", port ) );
                    
                    asio::write( socket, asio::buffer( raw.data( ), raw.size( ) ) );
                    
                    asio::error_code error;
                    char buffer[ 1024 ];
                    
                    //close( ) always shuts the socket after the reply, so the
                    //read terminates at EOF; the connection timeout is a backstop.
                    for ( ; ; )
                    {
                        const size_t length = socket.read_some( asio::buffer( buffer, sizeof( buffer ) ), error );
                        
                        if ( length > 0 )
                        {
                            result.response.append( buffer, length );
                        }
                        
                        if ( error )
                        {
                            break;
                        }
                    }
                    
                    socket.close( );
                }
                catch ( ... ) { }
                
                service.stop( );
            } );
        } );
        
        service.start( settings );
        
        if ( worker not_eq nullptr )
        {
            worker->join( );
        }
        
        result.error_status = error_status.load( );
        result.handler_called = handler_called.load( );
        return result;
    }
}

TEST_CASE( "validate empty method is rejected with 400", "[service]" )
{
    const auto outcome = send_raw_request( " /resource HTTP/1.1\r\nHost: localhost\r\n\r\n" );
    
    REQUIRE( outcome.handler_called == false );
    REQUIRE( outcome.error_status == 400 );
    REQUIRE( outcome.response.find( " 400" ) not_eq string::npos );
}

TEST_CASE( "validate empty header name is rejected with 400", "[service]" )
{
    const auto outcome = send_raw_request( "GET /resource HTTP/1.1\r\n: novalue\r\n\r\n" );
    
    REQUIRE( outcome.handler_called == false );
    REQUIRE( outcome.error_status == 400 );
    REQUIRE( outcome.response.find( " 400" ) not_eq string::npos );
}

TEST_CASE( "validate custom method is accepted", "[service]" )
{
    const auto outcome = send_raw_request( "CUSTOM /resource HTTP/1.1\r\nHost: localhost\r\n\r\n" );
    
    REQUIRE( outcome.error_status == -1 );
    REQUIRE( outcome.handler_called == true );
    REQUIRE( outcome.response.find( " 200" ) not_eq string::npos );
}

TEST_CASE( "validate legal header is accepted", "[service]" )
{
    const auto outcome = send_raw_request( "GET /resource HTTP/1.1\r\nHost: localhost\r\nAccept: text/plain\r\n\r\n" );
    
    REQUIRE( outcome.error_status == -1 );
    REQUIRE( outcome.handler_called == true );
    REQUIRE( outcome.response.find( " 200" ) not_eq string::npos );
}

#ifdef BUILD_SSL
TEST_CASE( "validate runtime_error is not thrown when SSLSettings passed into start", "[service]" )
{
    const auto ssl_settings = make_shared< SSLSettings >( );
    ssl_settings->set_port( 0 );
    
    const auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ssl_settings( ssl_settings );
    
    Service service;
    service.set_ready_handler( [ ]( Service & service )
    {
        service.stop( );
    } );
    
    REQUIRE_NOTHROW( service.start( settings ) );
}
#else
TEST_CASE( "validate runtime_error is thrown when SSLSettings passed into start", "[service]" )
{
    const auto settings = make_shared< Settings >( );
    settings->set_ssl_settings( make_shared< SSLSettings >( ) );
    
    Service service;
    REQUIRE_THROWS_AS( service.start( settings ), runtime_error );
    
    service.stop( );
}
#endif

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
