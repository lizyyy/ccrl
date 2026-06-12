//System Includes
#include <memory>
#include <string>
#include <thread>
#include <chrono>
#include <cstdlib>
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
using std::chrono::milliseconds;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;
using asio::system_error;

static bool g_custom_handler_invoked = false;

void custom_error_handler( const int, const exception&, const std::shared_ptr< Session > session )
{
    g_custom_handler_invoked = true;
    session->close( 555 );
}

void get_method_handler( const shared_ptr< Session > session )
{
    session->close( OK, "Hello, World!\n", { { "Content-Length", "14" }, { "Connection", "close" } } );
}

TEST_CASE( "set_error_handler nullptr restores default handler", "[service]" )
{
    g_custom_handler_invoked = false;

    auto resource = make_shared< Resource >( );
    resource->set_path( "test" );
    resource->set_method_handler( "GET", get_method_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    shared_ptr< thread > worker = nullptr;
    string response_data;

    Service service;
    service.publish( resource );

    // Set a custom error handler first.
    service.set_error_handler( custom_error_handler );

    // Restore the default handler by passing nullptr.
    service.set_error_handler( nullptr );

    service.set_ready_handler( [ &worker, &response_data ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        worker = make_shared< thread >( [ &service, port, &response_data ] ( )
        {
            io_context io_context;
            tcp::socket socket( io_context );
            tcp::resolver resolver( io_context );
            connect( socket, resolver.resolve( "localhost", port ) );

            // Send a malformed request line to trigger a parse error. The
            // socket read succeeds (so the session stays open), but
            // parse_request_line throws a runtime_error, invoking the error
            // handler with status 400.
            string request = "GARBAGE\r\n\r\n";
            socket.write_some( asio::buffer( request.data( ), request.size( ) ) );

            // Read whatever the server sends back.
            asio::streambuf response;
            std::error_code ec;
            asio::read_until( socket, response, "\r\n\r\n", ec );

            if ( not ec )
            {
                std::istream stream( &response );
                string line;
                std::getline( stream, line );
                response_data = line;
            }

            socket.close( );

            std::this_thread::sleep_for( seconds( 1 ) );
            service.stop( );
        } );
    } );

    service.start( settings );
    worker->join( );

    // The custom handler must NOT have been invoked because we restored the
    // default handler before starting the service.
    REQUIRE_FALSE( g_custom_handler_invoked );

    // The default handler sends a proper HTTP 400 response. If the handler
    // had been set to nullptr (the bug), the session would close silently
    // with no HTTP response.
    REQUIRE( response_data.find( "400" ) != string::npos );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
