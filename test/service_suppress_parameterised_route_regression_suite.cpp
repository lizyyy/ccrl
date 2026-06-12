//System Includes
#include <string>
#include <memory>
#include <thread>
#include <istream>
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
using std::function;
using std::shared_ptr;
using std::make_shared;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;

// Spin up a service configured by `setup`, issue `GET /resource/abc`, and
// return the HTTP status code parsed from the response status line.
static int request_status( const function< void ( Service& ) >& setup )
{
    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    shared_ptr< thread > worker = nullptr;
    int status = -1;

    Service service;
    setup( service );

    service.set_ready_handler( [ &worker, &status ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        worker = make_shared< thread >( [ &service, &status, port ]( )
        {
            try
            {
                io_context io;
                tcp::socket socket( io );
                tcp::resolver resolver( io );
                connect( socket, resolver.resolve( "localhost", port ) );

                const string request = "GET /resource/abc HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n";
                asio::write( socket, asio::buffer( request ) );

                asio::streambuf response;
                asio::read_until( socket, response, "\r\n" );

                std::istream stream( &response );
                string http_version;
                stream >> http_version >> status;

                socket.close( );
            }
            catch ( ... )
            {
                status = -1;
            }

            service.stop( );
        } );
    } );

    service.start( settings );

    if ( worker != nullptr )
    {
        worker->join( );
    }

    return status;
}

static shared_ptr< Resource > make_parameterised_resource( void )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "/resource/{name: .*}" );
    resource->set_method_handler( "GET", []( const shared_ptr< Session > session )
    {
        session->close( OK, "Hi", { { "Content-Length", "2" }, { "Connection", "close" } } );
    } );

    return resource;
}

TEST_CASE( "confirm a published parameterised route is reachable", "[service]" )
{
    const int status = request_status( []( Service & service )
    {
        service.publish( make_parameterised_resource( ) );
    } );

    REQUIRE( status == OK );
}

TEST_CASE( "confirm suppressing a parameterised route stops it matching", "[service]" )
{
    const int status = request_status( []( Service & service )
    {
        auto resource = make_parameterised_resource( );
        service.publish( resource );
        service.suppress( resource );
    } );

    REQUIRE( status == NOT_FOUND );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
