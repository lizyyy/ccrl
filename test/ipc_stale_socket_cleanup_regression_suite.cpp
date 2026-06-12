//System Includes
#include <string>
#include <thread>
#include <memory>
#include <cstdio>
#include <cstring>
#include <fstream>
#include <stdexcept>
#include <system_error>

#include <unistd.h>
#include <sys/un.h>
#include <sys/stat.h>
#include <sys/socket.h>

//Project Includes
#include <restbed>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::thread;
using std::ifstream;
using std::ofstream;
using std::shared_ptr;
using std::error_code;
using std::make_shared;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::io_context;
using asio::local::stream_protocol;

namespace
{
    //Create a Unix-domain socket file that has NO listener: bind a socket to the path and
    //close the descriptor without unlinking. This mimics a socket left behind on disk by a
    //service that exited abnormally - connecting to it yields ECONNREFUSED.
    void create_stale_socket( const string& path )
    {
        ::remove( path.data( ) );

        const int descriptor = ::socket( AF_UNIX, SOCK_STREAM, 0 );
        REQUIRE( descriptor >= 0 );

        sockaddr_un address { };
        address.sun_family = AF_UNIX;
        std::strncpy( address.sun_path, path.data( ), sizeof( address.sun_path ) - 1 );

        const int bound = ::bind( descriptor, reinterpret_cast< sockaddr* >( &address ), sizeof( address ) );
        REQUIRE( bound == 0 );

        //Deliberately skip listen( ) and skip unlink: the file persists with no listener.
        ::close( descriptor );
    }

    bool is_socket( const string& path )
    {
        struct stat status;
        return ::stat( path.data( ), &status ) == 0 and S_ISSOCK( status.st_mode );
    }

    bool path_exists( const string& path )
    {
        struct stat status;
        return ::stat( path.data( ), &status ) == 0;
    }
}

TEST_CASE( "ipc start removes a stale socket and rebinds", "[ipc]" )
{
    const string socket_path = "/tmp/restbed_ipc_stale_cleanup_regression.sock";

    create_stale_socket( socket_path );
    REQUIRE( is_socket( socket_path ) );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( socket_path );

    bool connected = false;
    shared_ptr< thread > worker = nullptr;

    Service service;
    service.set_ready_handler( [ &worker, &connected, socket_path ]( Service & service )
    {
        worker = make_shared< thread >( [ &service, &connected, socket_path ]( )
        {
            io_context io;
            stream_protocol::socket socket( io );

            error_code error;
            socket.connect( stream_protocol::endpoint( socket_path ), error );
            connected = not error;

            error_code ignored;
            socket.close( ignored );
            service.stop( );
        } );
    } );

    //The stale socket must be cleaned up so the service can bind and start successfully.
    REQUIRE_NOTHROW( service.start( settings ) );
    worker->join( );
    ::remove( socket_path.data( ) );

    REQUIRE( connected );
}

TEST_CASE( "ipc start refuses to remove a socket with a live listener", "[ipc]" )
{
    const string socket_path = "/tmp/restbed_ipc_live_listener_regression.sock";
    ::remove( socket_path.data( ) );

    //A foreign service actively listening on the path. listen( ) alone is enough for connect( )
    //to complete via the kernel backlog, so no io_context needs to be run here.
    io_context foreign_io;
    stream_protocol::acceptor foreign( foreign_io, stream_protocol::endpoint( socket_path ) );
    foreign.listen( );
    REQUIRE( is_socket( socket_path ) );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( socket_path );

    Service service;

    //Starting over a live socket must fail loudly rather than silently delete and hijack it.
    REQUIRE_THROWS( service.start( settings ) );

    //The foreign socket must be left intact and still accepting connections.
    io_context client_io;
    stream_protocol::socket client( client_io );
    error_code error;
    client.connect( stream_protocol::endpoint( socket_path ), error );
    REQUIRE( not error );

    error_code ignored;
    client.close( ignored );
    foreign.close( ignored );
    ::remove( socket_path.data( ) );
}

TEST_CASE( "ipc start does not delete a non-socket file at the path", "[ipc]" )
{
    const string socket_path = "/tmp/restbed_ipc_not_a_socket_regression.sock";
    ::remove( socket_path.data( ) );

    //Occupy the configured path with a regular file that must never be destroyed.
    {
        ofstream file( socket_path );
        file << "precious-data";
    }
    REQUIRE( path_exists( socket_path ) );
    REQUIRE( not is_socket( socket_path ) );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( socket_path );

    Service service;

    //Binding over a regular file cannot succeed, but the file must survive untouched.
    REQUIRE_THROWS( service.start( settings ) );

    REQUIRE( path_exists( socket_path ) );
    REQUIRE( not is_socket( socket_path ) );

    string contents;
    ifstream file( socket_path );
    std::getline( file, contents );
    REQUIRE( contents == "precious-data" );
    file.close( );

    ::remove( socket_path.data( ) );
}

int main( int argc, char* argv[] )
{
    return Catch::Session( ).run( argc, argv );
}
