//System Includes
#include <string>
#include <memory>
#include <thread>
#include <chrono>
#include <istream>
#include <iterator>
#include <stdexcept>

//Project Includes
#include <restbed>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::thread;
using std::exception;
using std::shared_ptr;
using std::make_shared;
using std::chrono::seconds;
using std::istreambuf_iterator;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;

static bool custom_handler_invoked = false;

void custom_error_handler( const int, const exception&, const shared_ptr< Session > session )
{
    custom_handler_invoked = true;

    if ( session not_eq nullptr and session->is_open( ) )
    {
        session->close( 599 );
    }
}

void get_method_handler( const shared_ptr< Session > session )
{
    session->close( OK, "Hello, World!\n", { { "Content-Length", "14" } } );
}

TEST_CASE( "validate set_error_handler(nullptr) restores the default error handler", "[service]" )
{
    custom_handler_invoked = false;

    auto resource = make_shared< Resource >( );
    resource->set_path( "test" );
    resource->set_method_handler( "GET", get_method_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    shared_ptr< thread > client = nullptr;
    shared_ptr< thread > watchdog = nullptr;
    string response = "";

    Service service;
    service.publish( resource );
    service.set_error_handler( custom_error_handler );   //first install a custom handler
    service.set_error_handler( nullptr );                //then restore the default handler

    service.set_ready_handler( [ &client, &watchdog, &response ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        //Unconditionally tears the service down so the test cannot hang, even if the
        //regression resurfaces and the server fails to produce a response.
        watchdog = make_shared< thread >( [ &service ]( )
        {
            std::this_thread::sleep_for( seconds( 2 ) );
            service.stop( );
        } );

        client = make_shared< thread >( [ &response, port ]( )
        {
            try
            {
                io_context io_context;
                tcp::socket socket( io_context );
                tcp::resolver resolver( io_context );
                connect( socket, resolver.resolve( "localhost", port ) );

                //A malformed request line (missing the HTTP version) routes through the
                //service error handler with a 400 status.
                const string request = "GET /test\r\n\r\n";
                asio::write( socket, asio::buffer( request.data( ), request.size( ) ) );

                asio::error_code error;
                asio::streambuf buffer;
                asio::read( socket, buffer, error );   //reads until the server closes the connection

                std::istream stream( &buffer );
                response = string( ( istreambuf_iterator< char >( stream ) ), istreambuf_iterator< char >( ) );
            }
            catch ( ... )
            {
                //Swallow client-side errors; the assertions below cover a missing response.
            }
        } );
    } );

    service.start( settings );
    client->join( );
    watchdog->join( );

    //Before the fix, set_error_handler(nullptr) left the handler null, so the error path
    //produced no response. With the default handler restored, the server replies with a
    //400 and the previously installed custom handler is never invoked.
    REQUIRE_FALSE( custom_handler_invoked );
    REQUIRE_FALSE( response.empty( ) );
    REQUIRE( response.find( "HTTP/" ) not_eq string::npos );
    REQUIRE( response.find( "400" ) not_eq string::npos );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
