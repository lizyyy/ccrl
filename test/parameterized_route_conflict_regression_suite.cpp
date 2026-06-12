//System Includes
#include <memory>
#include <stdexcept>

//Project Includes
#include <restbed>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::shared_ptr;
using std::make_shared;
using std::invalid_argument;

//Project Namespaces
using namespace restbed;

//External Namespaces

static shared_ptr< Resource > make_resource( const string& path )
{
    auto resource = make_shared< Resource >( );
    resource->set_path( path );
    resource->set_method_handler( "GET", [ ]( const shared_ptr< Session > session )
    {
        session->close( 200 );
    } );
    return resource;
}

TEST_CASE( "publishing identical literal paths is rejected", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/users" ) );

    REQUIRE_THROWS_AS( service.publish( make_resource( "/users" ) ), invalid_argument );
}

TEST_CASE( "publishing distinct literal paths succeeds", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/users" ) );

    REQUIRE_NOTHROW( service.publish( make_resource( "/orders" ) ) );
}

TEST_CASE( "publishing same regex with different parameter names is rejected", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/{id: [0-9]+}" ) );

    REQUIRE_THROWS_AS( service.publish( make_resource( "/{order_id: [0-9]+}" ) ), invalid_argument );
}

TEST_CASE( "publishing different regexes with different parameter names succeeds", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/{id: [0-9]+}" ) );

    REQUIRE_NOTHROW( service.publish( make_resource( "/{name: [a-z]+}" ) ) );
}

TEST_CASE( "publishing same regex in nested path with different parameter names is rejected", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/users/{id: [0-9]+}" ) );

    REQUIRE_THROWS_AS( service.publish( make_resource( "/users/{user_id: [0-9]+}" ) ), invalid_argument );
}

TEST_CASE( "publishing parameterized routes under distinct literal prefixes succeeds", "[service][route_conflict]" )
{
    Service service;
    service.publish( make_resource( "/users/{id: [0-9]+}" ) );

    REQUIRE_NOTHROW( service.publish( make_resource( "/orders/{id: [0-9]+}" ) ) );
}

TEST_CASE( "suppress then republish with different parameter name succeeds", "[service][route_conflict]" )
{
    Service service;

    auto first = make_resource( "/{id: [0-9]+}" );
    service.publish( first );
    service.suppress( first );

    REQUIRE_NOTHROW( service.publish( make_resource( "/{order_id: [0-9]+}" ) ) );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
