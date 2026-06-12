//System Includes
#include <memory>
#include <string>
#include <thread>
#include <chrono>
#include <atomic>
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
using std::atomic;
using std::shared_ptr;
using std::make_shared;
using std::chrono::seconds;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::ip::tcp;
using asio::connect;
using asio::io_context;

static void get_handler( const shared_ptr< Session > session )
{
    session->close( 200, "OK\n", { { "Content-Length", "3" }, { "Connection", "close" } } );
}

// Send an HTTP request and return the status code as an integer.
// Returns 0 on connection failure.
static int send_request_and_get_status( const string& port, const string& request_line )
{
    io_context io;
    tcp::socket socket( io );
    tcp::resolver resolver( io );
    connect( socket, resolver.resolve( "localhost", port ) );

    string request = request_line + " HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n";
    socket.write_some( asio::buffer( request.data( ), request.size( ) ) );

    asio::streambuf response;
    asio::error_code ec;
    asio::read_until( socket, response, "\r\n\r\n", ec );

    if ( ec )
    {
        return 0;
    }

    std::istream response_stream( &response );
    string http_version;
    int status_code = 0;
    string status_message;
    response_stream >> http_version >> status_code;

    return status_code;
}

TEST_CASE( "suppress parameterised route before start removes it from routing table", "[service][suppress]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "/users/{id: [0-9]+}" );
    resource->set_method_handler( "GET", get_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    atomic< int > status_code{ 0 };

    Service service;
    service.publish( resource );
    service.suppress( resource );

    shared_ptr< thread > worker = nullptr;
    service.set_ready_handler( [ &worker, &status_code ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        worker = make_shared< thread >( [ &service, port, &status_code ]( )
        {
            status_code = send_request_and_get_status( port, "GET /users/42" );
            service.stop( );
        } );
    } );

    service.start( settings );
    worker->join( );

    // After suppression the parameterised route must no longer match — expect 404.
    REQUIRE( status_code.load( ) == 404 );
}

TEST_CASE( "suppress non-parameterised route still works", "[service][suppress]" )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( "/health" );
    resource->set_method_handler( "GET", get_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    atomic< int > status_code{ 0 };

    Service service;
    service.publish( resource );
    service.suppress( resource );

    shared_ptr< thread > worker = nullptr;
    service.set_ready_handler( [ &worker, &status_code ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        worker = make_shared< thread >( [ &service, port, &status_code ]( )
        {
            status_code = send_request_and_get_status( port, "GET /health" );
            service.stop( );
        } );
    } );

    service.start( settings );
    worker->join( );

    REQUIRE( status_code.load( ) == 404 );
}

TEST_CASE( "suppress only the targeted parameterised resource, siblings remain reachable", "[service][suppress]" )
{
    auto user_resource = make_shared< Resource >( );
    user_resource->set_path( "/users/{id: [0-9]+}" );
    user_resource->set_method_handler( "GET", get_handler );

    auto health_resource = make_shared< Resource >( );
    health_resource->set_path( "/health" );
    health_resource->set_method_handler( "GET", get_handler );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );

    atomic< int > users_status{ 0 };
    atomic< int > health_status{ 0 };

    Service service;
    service.publish( user_resource );
    service.publish( health_resource );

    // Suppress only the parameterised user resource
    service.suppress( user_resource );

    shared_ptr< thread > worker = nullptr;
    service.set_ready_handler( [ &worker, &users_status, &health_status ]( Service & service )
    {
        const auto port = std::to_string( service.get_http_uri( )->get_port( ) );

        worker = make_shared< thread >( [ &service, port, &users_status, &health_status ]( )
        {
            users_status  = send_request_and_get_status( port, "GET /users/42" );
            health_status = send_request_and_get_status( port, "GET /health" );
            service.stop( );
        } );
    } );

    service.start( settings );
    worker->join( );

    REQUIRE( users_status.load( )  == 404 );
    REQUIRE( health_status.load( ) == 200 );
}

TEST_CASE( "publishing a parameterised route that collides with an existing one is rejected", "[service][publish]" )
{
    auto resource_a = make_shared< Resource >( );
    resource_a->set_path( "/items/{id: [0-9]+}" );
    resource_a->set_method_handler( "GET", get_handler );

    auto resource_b = make_shared< Resource >( );
    resource_b->set_path( "/items/{num: [0-9]+}" );
    resource_b->set_method_handler( "GET", get_handler );

    Service service;
    service.publish( resource_a );

    // resource_b sanitises to the same key "/items/[0-9]+" → must throw.
    REQUIRE_THROWS_AS( service.publish( resource_b ), std::invalid_argument );
}

TEST_CASE( "suppress parameterised route allows republishing with different parameter name", "[service][suppress]" )
{
    auto resource_a = make_shared< Resource >( );
    resource_a->set_path( "/items/{id: [0-9]+}" );
    resource_a->set_method_handler( "GET", get_handler );

    auto resource_b = make_shared< Resource >( );
    resource_b->set_path( "/items/{num: [0-9]+}" );
    resource_b->set_method_handler( "GET", get_handler );

    Service service;
    service.publish( resource_a );
    service.suppress( resource_a );

    // After suppression, publishing a resource with the same sanitised path should succeed.
    REQUIRE_NOTHROW( service.publish( resource_b ) );
}

int main( int argc, char* argv[] )
{
    return Catch::Session( ).run( argc, argv );
}
